//go:build ignore

// See docs/testing.md for build flags. Exercise the production WebView without driving
// other windows. Substitute only OS picker responses and the native drop event.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var web embed.FS

func main() {
	if err := smoke(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func smoke() error {
	dir, err := os.MkdirTemp("", "mendifold-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "copy.stl")
	sentinel := filepath.Join(dir, "existing.stl")
	warned := filepath.Join(dir, "warned.stl")
	tiny := filepath.Join(dir, "tiny.stl")
	if err = os.WriteFile(tiny, []byte("solid\nfacet normal 0 0 1 outer loop vertex 0 0 0 vertex 1e-307 0 0 vertex 0 1e-307 0 endloop endfacet\nendsolid"), 0600); err != nil {
		return err
	}
	dropped := filepath.Join(dir, "модель 1.stl")
	if err = os.WriteFile(sentinel, []byte("keep"), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(dropped, []byte("solid\nfacet normal 0 0 1 outer loop vertex 0 0 0 vertex 1 0 0 vertex 0 1 0 endloop endfacet\nendsolid"), 0600); err != nil {
		return err
	}
	parts := filepath.Join(dir, "parts.stl")
	selected := filepath.Join(dir, "selected.stl")
	all := filepath.Join(dir, "all.stl")
	twoParts := func(offset int, opening bool) []byte {
		var model bytes.Buffer
		model.WriteString("solid\n")
		for _, x := range []int{0, offset} {
			points := [4][3]int{{x, 0, 0}, {x + 2, 0, 0}, {x, 2, 0}, {x, 0, 2}}
			for j, face := range [][3]int{{0, 2, 1}, {0, 1, 3}, {2, 0, 3}, {1, 2, 3}} {
				if opening && x == offset && j == 3 {
					continue
				}
				model.WriteString("facet normal 0 0 0 outer loop ")
				for _, i := range face {
					p := points[i]
					fmt.Fprintf(&model, "vertex %d %d %d ", p[0], p[1], p[2])
				}
				model.WriteString("endloop endfacet\n")
			}
		}
		model.WriteString("endsolid\n")
		return model.Bytes()
	}
	if err = os.WriteFile(parts, twoParts(10, false), 0600); err != nil {
		return err
	}
	// Leave the last tetrahedron open. The separate fill action must
	// preserve all seven source triangles and restore only the missing one.
	opening := filepath.Join(dir, "opening.stl")
	filled := filepath.Join(dir, "filled.stl")
	// Move the second shell to distinguish this fill from the earlier saves.
	openData := twoParts(18, true)
	if err = os.WriteFile(opening, openData, 0600); err != nil {
		return err
	}
	seam := filepath.Join(dir, "seam.stl")
	const seamData = "solid\n" +
		"facet normal 0 0 1 outer loop vertex 0 0 0 vertex 0 1 0 vertex -1 0 0 endloop endfacet\n" +
		"facet normal 0 0 1 outer loop vertex 5e-7 0 0 vertex 1.0000005 0 0 vertex 5e-7 1 0 endloop endfacet\nendsolid\n"
	if err = os.WriteFile(seam, []byte(seamData), 0600); err != nil {
		return err
	}
	a := NewApp()
	var fillCandidate []byte
	var saves atomic.Int32
	a.publisher.Remove = func(name string) error {
		if saves.Load() == 4 {
			return os.ErrPermission
		}
		return os.Remove(name)
	}
	result := make(chan string, 1)
	watchdog := time.AfterFunc(60*time.Second, func() { panic("WebView test timed out") })
	defer watchdog.Stop()
	err = wails.Run(&options.App{
		Title: "Mendifold verification", Width: 1280, Height: 800,
		AssetServer: &assetserver.Options{Assets: web},
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		Bind:        []interface{}{a},
		OnStartup: func(ctx context.Context) {
			a.startup(ctx)
			runtime.EventsOn(ctx, "smoke-stage", func(args ...interface{}) { fmt.Println(args...) })
			a.chooseInput = func() (string, error) {
				if saves.Load() == 7 {
					return seam, nil
				}
				if saves.Load() == 6 {
					return opening, nil
				}
				if saves.Load() == 4 {
					return parts, nil
				}
				if saves.Load() == 3 {
					return tiny, nil
				}
				return "", nil
			}
			a.chooseOutput = func(string) (string, error) {
				switch saves.Add(1) {
				case 1:
					return "", nil
				case 2:
					return sentinel, nil
				case 4:
					return warned, nil
				case 5:
					return selected, nil
				case 6:
					return all, nil
				case 7:
					a.mu.Lock()
					fillCandidate = bytes.Clone(a.candidate.data)
					a.mu.Unlock()
					return filled, nil
				default:
					return out, nil
				}
			}
			runtime.EventsOn(ctx, "smoke-drop", func(...interface{}) {
				runtime.EventsEmit(ctx, "wails:file-drop", 10, 10, []string{dropped})
			})
			runtime.EventsOnce(ctx, "smoke-result", func(args ...interface{}) {
				result <- fmt.Sprint(args...)
				runtime.Quit(ctx)
			})
		},
		OnDomReady: func(ctx context.Context) {
			fmt.Println("Desktop WebView ready")
			runtime.WindowExecJS(ctx, "void "+checks)
		},
	})
	if err != nil {
		return err
	}
	select {
	case msg := <-result:
		if msg != "ok" {
			return fmt.Errorf("WebView: %s", msg)
		}
	default:
		return fmt.Errorf("closed before WebView verification")
	}
	if b, err := os.ReadFile(sentinel); err != nil || string(b) != "keep" {
		return fmt.Errorf("destination was changed")
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	if sum := fmt.Sprintf("%x", sha256.Sum256(b)); sum != "741e9f4267c7ec734045a63fe94d136e7a9376a19eda551d47165aef21f7cdae" {
		return fmt.Errorf("wrong saved bytes: %s", sum)
	}
	first, err := os.ReadFile(selected)
	if err != nil {
		return err
	}
	second, err := os.ReadFile(all)
	if err != nil {
		return err
	}
	if !bytes.Equal(first, second) || bytes.Count(first, []byte("facet normal")) != 8 {
		return fmt.Errorf("selection changed the saved model or lost faces")
	}
	saved, err := os.ReadFile(filled)
	if err != nil || bytes.Count(saved, []byte("facet normal")) != 8 {
		return fmt.Errorf("missing filled copy or wrong triangle count")
	}
	if !bytes.Equal(saved, fillCandidate) || bytes.Equal(saved, first) {
		return fmt.Errorf("saved fill must match the verified preview and differ from the previous two-shell copy")
	}
	if source, err := os.ReadFile(opening); err != nil || !bytes.Equal(source, openData) {
		return fmt.Errorf("fill changed the source")
	}
	if source, err := os.ReadFile(seam); err != nil || string(source) != seamData || saves.Load() != 7 {
		return fmt.Errorf("nearby vertex inspection changed the source or requested Save")
	}
	fmt.Println("PASS production WebView, nearby vertex review, explicit fill and save, shell selection and full save parity, empty launch, viewer focus, source shell focus and candidate scan, preview, cancellation, retry, save from Original, tiny model rejection, cleanup warning, drop event, unsafe repair")
	return nil
}

const checks = `(async()=>{
 const find = s=>document.querySelector(s)
 const text = s=>find(s)?.textContent||""
 const wait = async (name,predicate)=>{
  window.runtime.EventsEmit('smoke-stage',name)
  await new Promise(resolve=>setTimeout(resolve,30))
  const start=performance.now()
  while(!predicate()){
   if(performance.now()-start>14000) throw Error(name+" "+document.body.innerText.slice(0,500))
   await new Promise(resolve=>setTimeout(resolve,30))
  }
 }
 const errors=[]
 addEventListener('error',e=>errors.push(e.message))
 addEventListener('unhandledrejection',e=>errors.push(String(e.reason)))
 const click = s=>find(s).click()
 const ready = s=>find(s) && !find(s).disabled
 await wait('empty launch',()=>ready('#empty #open')&&ready('#empty #demo')&&!find('#view'))
 click('#empty #demo')
 await wait('sample',()=>ready('#repair')&&text('#issue-multi').includes('128')&&text('[aria-label="Selected location"] h2').includes('of 29'))
 const view=find('#view')
 view.focus()
 view.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowRight',bubbles:true}))
 await wait('keyboard focus',()=>document.activeElement===view&&getComputedStyle(view).outlineStyle!=='none')
 for(const type of ['pointerdown','pointerup']) {
  view.dispatchEvent(new PointerEvent(type,{bubbles:true,pointerType:'mouse'}))
 }
 view.click()
 await wait('pointer focus',()=>document.activeElement===view&&getComputedStyle(view).outlineStyle==='none'&&getComputedStyle(view).borderWidth==='0px')
 if(find('#independent-solids').checked) throw Error('orientation enabled by default')
 click('#independent-solids')
 await wait('orientation opt-in',()=>find('#independent-solids').checked)
 click('#scan')
 await wait('source scan',()=>ready('#repair')&&text('.intersections').includes('0 pairs')&&text('#shell-detail').includes('Indeterminate'))
 click('#focus-shell')
 await wait('shell focus',()=>text('#shell-detail').includes('Selected')&&find('#xray').getAttribute('aria-pressed')==='true')
 click('#repair')
 await wait('verification',()=>ready('#save')&&text('#issue-contact').includes('23'))
 await wait('separate candidate',()=>text('.intersections').includes('Not scanned')&&!find('#independent-solids').checked&&!find('#shell-detail'))
 click('#scan')
 await wait('candidate scan',()=>ready('#save')&&text('.intersections').includes('0 pairs'))
 click('#open')
 await wait('cancel open',()=>ready('#save'))
 click('#save')
 await wait('cancel save',()=>ready('#save'))
 click('#save')
 await wait('no overwrite',()=>ready('#save')&&text('#notice').includes('already exists'))
 click('#before')
 await wait('original',()=>text('#stats').includes('28,192')&&text('#shell-detail').includes('Selected'))
 click('#save')
 await wait('save',()=>ready('#save')&&text('#notice').includes('copy.stl')&&!text('#notice').includes('Warning'))
 click('#open')
 await wait('tiny model refused',()=>ready('#save')&&text('#notice').includes('CLI')&&text('#stats').includes('28,192'))
 click('#save')
 await wait('cleanup warning',()=>ready('#save')&&text('#notice').includes('warned.stl')&&text('#notice').includes('.mendifold-')&&text('#notice').includes('Warning'))
 click('#cancel')
 await wait('return',()=>ready('#repair'))
 window.runtime.EventsEmit('smoke-drop')
 await wait('drop',()=>text('#name')==='модель 1.stl'&&text('#issue-open').includes('3'))
 await wait('scan reset',()=>text('.intersections').includes('Not scanned')&&!find('#independent-solids').checked&&!find('#shell-detail'))
 click('#repair')
 await wait('refusal',()=>ready('#focus-guidance')&&text('#repair-guidance').toLowerCase().includes('boundary')&&!find('#save'))
 find('#focus-guidance').focus()
 click('#focus-guidance')
 await wait('refusal location',()=>find('#xray').getAttribute('aria-pressed')==='true'&&!find('#save'))
 click('#dismiss-guidance')
 await wait('guidance dismissed',()=>!find('#repair-guidance')&&ready('#repair'))
 click('#open')
 await wait('two parts',()=>text('#component-detail')==='All 2 shells'&&text('.intersections').includes('Not scanned'))
 const step=key=>find('#view').dispatchEvent(new KeyboardEvent('keydown',{key,bubbles:true}))
 step(']')
 await wait('shell selection',()=>text('#component-detail').includes('Shell 1 of 2')&&ready('#component-focus'))
 click('#component-focus')
 await wait('fit selection',()=>text('#scale')!=='100%'&&find('#xray').getAttribute('aria-pressed')==='true')
 click('#repair')
 await wait('complete candidate',()=>ready('#save')&&text('#component-detail')==='All 2 shells')
 click('#component-prev')
 await wait('second candidate shell',()=>text('#component-detail').includes('Shell 2 of 2'))
 click('#before')
 await wait('first original shell',()=>text('#component-detail').includes('Shell 1 of 2'))
 click('#save')
 await wait('save selected',()=>ready('#save')&&text('#notice').includes('selected.stl'))
 click('#cancel')
 await wait('restore shell',()=>ready('#repair')&&text('#component-detail').includes('Shell 1 of 2'))
 click('#show-all')
 await wait('show all',()=>text('#component-detail')==='All 2 shells'&&text('#scale')==='100%')
 click('#repair')
 await wait('preview all',()=>ready('#save')&&text('#component-detail')==='All 2 shells')
 click('#save')
 await wait('save all',()=>ready('#save')&&text('#notice').includes('all.stl'))
 click('#open')
 await wait('triangular opening',()=>text('#name')==='opening.stl'&&ready('#preview-hole')&&!find('#save'))
 click('#repair')
 await wait('ordinary refusal',()=>ready('#preview-hole')&&find('#repair-guidance')&&!find('#save'))
 click('#dismiss-guidance')
 click('#component-prev')
 click('[aria-label="Selected location"] summary')
 await wait('opening selection',()=>!find('#repair-guidance')&&text('#component-detail').includes('Shell 2 of 2')&&ready('#focusEdge'))
 click('#preview-hole')
 await wait('fill preview',()=>ready('#focus-hole')&&ready('#save')&&text('#stats').includes('8 triangles'))
 click('#focus-hole')
 await wait('focus filled face',()=>find('#xray').getAttribute('aria-pressed')==='true'&&text('#scale')!=='100%')
 click('#before')
 await wait('original opening',()=>text('#stats').includes('7 triangles')&&text('#component-detail').includes('Shell 2 of 2')&&ready('#focusEdge'))
 click('#focus-hole')
 await wait('focus opening',()=>text('#component-detail').includes('All 2 shells')&&!find('#focusEdge'))
 click('#save')
 await wait('save filled copy',()=>ready('#save')&&text('#notice').includes('filled.stl'))
 click('#cancel')
 await wait('leave fill',()=>ready('#preview-hole')&&!find('#save')&&!find('#focus-hole'))
 click('#open')
 await wait('seam',()=>text('#name')==='seam.stl'&&ready('#scan-near')&&!find('#near-detail'))
 click('#scan-near')
 await wait('nearby pairs',()=>ready('#focus-near')&&text('#near-detail').includes('Example 1 of 2')&&text('#scale')==='100%')
 click('#focus-near')
 await wait('nearby focus',()=>text('#near-detail').includes('Selected')&&find('#xray').getAttribute('aria-pressed')==='true'&&text('#scale')!=='100%')
 click('#near-next')
 await wait('second nearby pair',()=>text('#near-detail').includes('Example 2 of 2')&&text('#near-detail').includes('ID 5'))
 click('#clear-near')
 await wait('leave nearby review',()=>!find('#clear-near')&&!find('#save')&&find('#issue-open').getAttribute('aria-pressed')==='true')
 click('#repair')
 await wait('seam still open',()=>ready('#focus-guidance')&&!find('#save'))
 if(errors.length) throw Error(errors.join(', '))
})().then(()=>window.runtime.EventsEmit('smoke-result','ok'),e=>window.runtime.EventsEmit('smoke-result',String(e)))`
