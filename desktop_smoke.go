//go:build ignore

// See docs/testing.md for build flags. Exercise the production WebView without driving
// other windows. Substitute only OS picker responses and the native drop event.
package main

import (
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
	a := NewApp()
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
	fmt.Println("PASS production WebView, empty launch, viewer focus, preview, cancellation, retry, save from Original, tiny model rejection, cleanup warning, drop event, unsafe repair")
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
 await wait('sample',()=>ready('#repair')&&text('#issue-multi').includes('128')&&text('h2').includes('of 29'))
 const view=find('#view')
 view.focus()
 view.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowRight',bubbles:true}))
 await wait('keyboard focus',()=>document.activeElement===view&&getComputedStyle(view).outlineStyle!=='none')
 for(const type of ['pointerdown','pointerup']) {
  view.dispatchEvent(new PointerEvent(type,{bubbles:true,pointerType:'mouse'}))
 }
 view.click()
 await wait('pointer focus',()=>document.activeElement===view&&getComputedStyle(view).outlineStyle==='none'&&getComputedStyle(view).borderWidth==='0px')
 click('#repair')
 await wait('verification',()=>ready('#save')&&text('#issue-contact').includes('23'))
 click('#open')
 await wait('cancel open',()=>ready('#save'))
 click('#save')
 await wait('cancel save',()=>ready('#save'))
 click('#save')
 await wait('no overwrite',()=>ready('#save')&&text('#notice').includes('already exists'))
 click('#before')
 await wait('original',()=>text('#stats').includes('28,192'))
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
 click('#repair')
 await wait('refusal',()=>text('#notice').includes('boundary')&&!find('#save'))
 if(errors.length) throw Error(errors.join(', '))
})().then(()=>window.runtime.EventsEmit('smoke-result','ok'),e=>window.runtime.EventsEmit('smoke-result',String(e)))`
