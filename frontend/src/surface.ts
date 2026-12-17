import type { Model } from './mesh'
import type { Projection } from './projection'

// Model-relative coordinates keep large translations and STL units out of
// float32 buffers. Z stays in model space even at high magnification.
const vertex = `#version 300 es
layout(location=0) in vec3 position;
layout(location=1) in vec3 normal;
uniform vec3 right, up, eye, target;
uniform vec2 zoom, pan;
layout(location=2) in float selected;
uniform bool shellXray;
flat out float shade, accent;
void main() {
  vec3 p=position-target;
  vec2 xy=vec2(dot(p,right), dot(p,up));
  gl_Position=vec4(xy*zoom+pan, -2.0*dot(position,eye), 1.0);
  accent=selected;
  // Reserve the near half of the depth range for the focused shell in X-ray.
  if(shellXray) gl_Position.z=0.5*gl_Position.z+0.5-selected;
  float d=dot(eye,normal);
  float lit=sign(d)*(0.55*d+0.69*dot(normal,up)-0.44*dot(normal,right));
  shade=105.0+89.0*lit+25.0*pow(max(0.0,lit),9.0)+24.0*pow(max(0.0,1.0-abs(d)),3.0);
}`
const fragment = `#version 300 es
precision highp float;
flat in float shade, accent;
out vec4 color;
void main() {
  vec3 rgb=accent>0.5 ? vec3(145.0+0.65*shade, 60.0+0.65*shade, 0.2*shade)
                      : shade+vec3(-12.0,3.0,17.0);
  // Tag the selected surface in the offscreen alpha channel.
  color=vec4(rgb/255.0,1.0-0.5*accent);
}`

// The original relief filter compares opposing neighbors at two radii.
// Sampling a depth texture keeps the full image on the GPU.
const screen = `#version 300 es
void main() {
  gl_Position=vec4(gl_VertexID==1?3.0:-1.0, gl_VertexID==2?3.0:-1.0, 0, 1);
}`
const relief = `#version 300 es
precision highp float;
uniform highp sampler2D surface, depths;
uniform float scale, rim;
bool selectedAt(vec2 uv) {
  return abs(texture(surface,uv).a-0.5)<0.1;
}
bool atRim(vec2 uv, vec2 d) {
  return !selectedAt(uv+vec2(d.x,0)) || !selectedAt(uv-vec2(d.x,0))
      || !selectedAt(uv+vec2(0,d.y)) || !selectedAt(uv-vec2(0,d.y));
}
out vec4 result;
float pairAt(vec2 uv, vec2 delta, float center, float factor) {
  float a=(center-texture(depths,uv-delta).r)*factor;
  float b=(center-texture(depths,uv+delta).r)*factor;
  return max(abs(a),abs(b))<5.0 ? clamp(a+b,0.0,1.0) : 0.0;
}
void main() {
  vec2 size=vec2(textureSize(surface,0));
  vec2 uv=gl_FragCoord.xy/size;
  result=texture(surface,uv);
  if(result.a==0.0) return;
  if(result.a<0.75) {
    result.a=1.0;
    vec2 d=vec2(rim)/size;
    if(atRim(uv,2.0*d)) {
      result.rgb=(atRim(uv,d) ? vec3(120.0,60.0,12.0) : vec3(255.0,214.0,87.0))/255.0;
      return;
    }
  }
  float center=texture(depths,uv).r;
  float radius=ceil(min(size.x,size.y)*0.015);
  float shadow=0.0;
  for(int i=0;i<2;i++) {
    vec2 stepUV=radius/size;
    float factor=scale/radius;
    shadow+=pairAt(uv,vec2(stepUV.x,0),center,factor)
          + pairAt(uv,vec2(0,stepUV.y),center,factor)
          + pairAt(uv,stepUV,center,factor)
          + pairAt(uv,vec2(stepUV.x,-stepUV.y),center,factor);
    radius=ceil(radius*0.3);
  }
  result.rgb-=vec3(shadow*(6.0/255.0));
}`

export function createSurface(canvas: HTMLCanvasElement) {
  const gl = canvas.getContext('webgl2', { antialias: false, depth: false, alpha: true })
  if (!gl) return null
  const dispose: (() => void)[] = []
  function release() {
    for (const free of dispose.splice(0)) free()
  }
  function program(g: WebGL2RenderingContext, vs: string, fs: string) {
    const p = g.createProgram()!
    dispose.push(() => g.deleteProgram(p))
    for (const [type, source] of [
      [g.VERTEX_SHADER, vs],
      [g.FRAGMENT_SHADER, fs],
    ] as const) {
      const s = g.createShader(type)!
      g.shaderSource(s, source)
      g.compileShader(s)
      g.attachShader(p, s)
      g.deleteShader(s)
    }
    g.linkProgram(p)
    if (!g.getProgramParameter(p, g.LINK_STATUS)) throw Error(g.getProgramInfoLog(p) || 'Shader link failed')
    return p
  }
  try {
    const mesh = program(gl, vertex, fragment)
    const light = program(gl, screen, relief)
    const uniform = (name: string) => gl.getUniformLocation(mesh, name)
    const right = uniform('right'),
      up = uniform('up'),
      eye = uniform('eye')
    const target = uniform('target'),
      zoom = uniform('zoom'),
      pan = uniform('pan')
    const rim = gl.getUniformLocation(light, 'rim')
    const scale = gl.getUniformLocation(light, 'scale')
    gl.useProgram(light)
    gl.uniform1i(gl.getUniformLocation(light, 'depths'), 1)
    const shellXray = uniform('shellXray')
    let selected: number[] | undefined
    const mask = gl.createBuffer()
    const buffer = gl.createBuffer()
    const fb = gl.createFramebuffer()
    dispose.push(
      () => gl.deleteBuffer(mask),
      () => gl.deleteBuffer(buffer),
      () => gl.deleteFramebuffer(fb)
    )
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer)
    for (let i = 0; i < 2; i++) {
      gl.enableVertexAttribArray(i)
      gl.vertexAttribPointer(i, 3, gl.FLOAT, false, 24, 12 * i)
    }
    let width = 0,
      height = 0,
      current: Model | undefined
    gl.bindFramebuffer(gl.FRAMEBUFFER, fb)
    for (let i = 0; i < 2; i++) {
      const tex = gl.createTexture()
      dispose.push(() => gl.deleteTexture(tex))
      gl.activeTexture(gl.TEXTURE0 + i)
      gl.bindTexture(gl.TEXTURE_2D, tex)
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
      gl.framebufferTexture2D(
        gl.FRAMEBUFFER,
        i ? gl.DEPTH_ATTACHMENT : gl.COLOR_ATTACHMENT0,
        gl.TEXTURE_2D,
        tex,
        0
      )
    }
    return {
      release,
      draw(model: Model, view: Projection, W: number, H: number, shell?: number[], xray = false) {
        const span = model.span || 1
        gl.bindFramebuffer(gl.FRAMEBUFFER, fb)
        if (width !== W || height !== H) {
          canvas.width = width = W
          canvas.height = height = H
          gl.viewport(0, 0, W, H)
          gl.activeTexture(gl.TEXTURE0)
          gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, W, H, 0, gl.RGBA, gl.UNSIGNED_BYTE, null)
          gl.activeTexture(gl.TEXTURE1)
          gl.texImage2D(
            gl.TEXTURE_2D,
            0,
            gl.DEPTH_COMPONENT24,
            W,
            H,
            0,
            gl.DEPTH_COMPONENT,
            gl.UNSIGNED_INT,
            null
          )
          if (gl.checkFramebufferStatus(gl.FRAMEBUFFER) !== gl.FRAMEBUFFER_COMPLETE)
            throw Error('Surface unavailable')
        }
        if (current !== model) {
          const data = new Float32Array(model.faces.length * 18)
          let offset = 0
          for (const { ids, normal } of model.faces)
            for (const id of ids) {
              for (let j = 0; j < 3; j++) data[offset++] = (model.points[id][j] - model.mid[j]) / span
              for (let j = 0; j < 3; j++) data[offset++] = normal[j]
            }
          gl.bindBuffer(gl.ARRAY_BUFFER, buffer)
          gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW)
          if (gl.getError() !== gl.NO_ERROR) throw Error('Geometry upload failed')
          current = model
        }
        if (selected !== shell) {
          if (shell) {
            const flags = new Uint8Array(3 * model.faces.length)
            for (const face of shell) flags.fill(1, 3 * face, 3 * face + 3)
            gl.bindBuffer(gl.ARRAY_BUFFER, mask)
            gl.bufferData(gl.ARRAY_BUFFER, flags, gl.DYNAMIC_DRAW)
            gl.enableVertexAttribArray(2)
            gl.vertexAttribPointer(2, 1, gl.UNSIGNED_BYTE, false, 0, 0)
            if (gl.getError() !== gl.NO_ERROR) throw Error('Shell highlight upload failed')
          } else gl.disableVertexAttribArray(2)
          selected = shell
        }
        const { camera, w, h } = view
        gl.enable(gl.DEPTH_TEST)
        gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
        gl.useProgram(mesh)
        gl.uniform1i(shellXray, shell && xray ? 1 : 0)
        gl.uniform3fv(right, view.right)
        gl.uniform3fv(up, view.up)
        gl.uniform3fv(eye, view.eye)
        gl.uniform3fv(
          target,
          camera.at.map((v, i) => (v - model.mid[i]) / span)
        )
        gl.uniform2f(zoom, (2 * view.scale * span) / w, (2 * view.scale * span) / h)
        gl.uniform2f(pan, (2 * camera.x) / w, (-2 * camera.y) / h)
        gl.drawArrays(gl.TRIANGLES, 0, model.faces.length * 3)
        gl.bindFramebuffer(gl.FRAMEBUFFER, null)
        gl.disable(gl.DEPTH_TEST)
        gl.useProgram(light)
        gl.uniform1f(rim, Math.max(1, Math.round(W / w)))
        gl.uniform1f(scale, (view.scale * span * W * (shell && xray ? 2 : 1)) / w)
        gl.drawArrays(gl.TRIANGLES, 0, 3)
      },
    }
  } catch (error) {
    release()
    throw error
  }
}
