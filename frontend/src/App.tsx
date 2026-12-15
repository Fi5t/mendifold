import { useEffect, useState, useSyncExternalStore } from 'react'
import { Icon, Logo } from './Icon'
import { Inspector, subscribeRuntime } from './inspector'
import type { State } from './inspector'
import { Panel, Stats } from './Panel'
import { Viewer } from './Viewport'
import './App.css'

function Feedback({ state, ui }: { state: State; ui: Inspector }) {
  const { job, stage, error, notice, warning } = state
  useEffect(() => {
    if (!notice || warning) return
    const timer = setTimeout(() => ui.dismiss(), 7000)
    return () => clearTimeout(timer)
  }, [notice, warning, ui])
  if (!job && !error && !notice) return null
  return (
    <div id="notice" className={error ? 'failure' : ''}>
      {job ? (
        <>
          <progress aria-label="Processing" />
          <span role="status">{stage}</span>
          <button onClick={() => ui.cancel()}>Cancel</button>
        </>
      ) : (
        <>
          <Icon name={error ? 'error' : warning ? 'warning' : 'check'} color={warning ? '#ffd483' : undefined} />
          <span role={error || warning ? 'alert' : 'status'}>
            {error || notice}
            {warning && <><br />Warning: {warning}</>}
          </span>
          <button aria-label="Dismiss" onClick={() => ui.dismiss()}>
            ×
          </button>
        </>
      )}
    </div>
  )
}

export default function App() {
  const [ui] = useState(
    () =>
      new Inspector(() => {
        const app = window.go?.main?.App
        if (!app) throw Error('The STL engine is unavailable. Open Mendifold in the desktop app.')
        return app
      })
  )
  const state = useSyncExternalStore(ui.subscribe, ui.panelSnapshot)
  const { scene, preview, job, saving } = state
  const [dark, setDark] = useState(document.documentElement.dataset.theme === 'dark')
  const [dropping, setDropping] = useState(false)
  const [keyboardFocus, setKeyboardFocus] = useState(false)
  const busy = !!job || saving

  useEffect(() => {
    if (window.runtime) return subscribeRuntime(ui, window.runtime)
  }, [ui])

  useEffect(() => {
    function dragover(e: DragEvent) {
      e.preventDefault()
      setDropping(true)
    }
    function leave(e: DragEvent) {
      if (!e.relatedTarget) setDropping(false)
    }
    function drop(e: DragEvent) {
      e.preventDefault()
      setDropping(false)
      const files = e.dataTransfer?.files
      if (files?.length) ui.drop(files)
    }
    function keydown(e: KeyboardEvent) {
      if (e.key === 'Tab' || (e.target instanceof HTMLElement && e.target.id === 'view')) {
        setKeyboardFocus(true)
      }
      if (e.key === 'Escape' && ui.snapshot().job) ui.cancel()
    }
    window.addEventListener('dragover', dragover)
    window.addEventListener('dragleave', leave)
    window.addEventListener('drop', drop)
    window.addEventListener('keydown', keydown)
    return () => {
      window.removeEventListener('dragover', dragover)
      window.removeEventListener('dragleave', leave)
      window.removeEventListener('drop', drop)
      window.removeEventListener('keydown', keydown)
    }
  }, [ui])

  function toggleTheme() {
    const theme = dark ? 'light' : 'dark'
    document.documentElement.dataset.theme = theme
    try {
      localStorage.setItem('mendifold.theme', theme)
    } catch {
      /* Keep this session's choice. */
    }
    setDark(!dark)
  }
  const themeLabel = dark ? 'Switch to light mode' : 'Switch to dark mode'
  const name = preview?.original.model.name || scene?.model.name || 'No file open'
  const open = (
    <button id="open" disabled={busy} onClick={() => ui.load('Open')}>
      <Icon name="folder" />
      Open STL
    </button>
  )
  const sample = (
    <button id="demo" disabled={busy} className="flat" onClick={() => ui.load('Sample')}>
      Load sample
    </button>
  )

  return (
    <>
      <header>
        <Logo />
        <div className="divider" />
        <span id="name" title={name} aria-live="polite">
          {name}
        </span>
        <div className="spacer" />
        {scene && (
          <>
            {!state.sample && sample}
            {open}
          </>
        )}
        <button id="theme" aria-label={themeLabel} title={themeLabel} onClick={toggleTheme}>
          <Icon name={dark ? 'sun' : 'moon'} />
        </button>
      </header>
      <main className={scene ? '' : 'empty'}>
        <section
          id="stage"
          className={dropping ? 'drop' : ''}
          aria-label="3D viewer"
          data-keyboard-focus={keyboardFocus}
          onPointerDownCapture={() => setKeyboardFocus(false)}
        >
          {scene ? (
            <Viewer ui={ui} scene={scene} dark={dark} />
          ) : (
            <div id="empty">
              <h1>Drop an STL here</h1>
              {open}
              {sample}
              <p>Binary or ASCII STL · Up to 24 MB and 150,000 triangles</p>
            </div>
          )}
          <Feedback ui={ui} state={state} />
        </section>
        {scene && <Panel key={preview?.original.model.id || scene.model.id} ui={ui} state={state} />}
      </main>
      {scene && <Stats scene={scene} />}
    </>
  )
}
