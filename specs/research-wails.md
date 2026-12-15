# macOS STL import and safe export in Wails 2.16.0

## Import once

Set both `EnableFileDrop` and `DisableWebViewDrop` on `options.App.DragAndDrop`. Register one Go `runtime.OnFileDrop` callback at startup for whole-window import. Route it and `runtime.OpenFileDialog` to the same loader. If only a designated zone accepts drops, use JS `OnFileDrop(callback, true)` with `--wails-drop-target: drop` instead of the Go listener. Pass false for a whole-window JS listener. Unregister on teardown. Avoid processing a second DOM drop.

The native drop settings control forwarding in [WailsWebView.m](https://github.com/wailsapp/wails/blob/457bf210d5eb976ff3726c8629f7725575163307/v2/internal/frontend/desktop/darwin/WailsWebView.m#L22-L72).

| EnableFileDrop | DisableWebViewDrop | Native messages | Calls to superclass |
|---|---|---:|---:|
| false | either | 0 | 1 |
| true | false | 1 | 1 |
| true | true | 1 | 0 |

Forwarding permits WebKit handling. It does not guarantee a DOM event. [Dispatcher](https://github.com/wailsapp/wails/blob/457bf210d5eb976ff3726c8629f7725575163307/v2/internal/frontend/dispatcher/draganddrop.go#L9-L33) splits paths on newlines, so reject ambiguous or multiple paths and offer Open. Require one nonempty absolute path, check file type, enforce byte and triangle budgets, and parse content. The [JS target filter](https://github.com/wailsapp/wails/blob/457bf210d5eb976ff3726c8629f7725575163307/v2/internal/frontend/runtime/desktop/draganddrop.js#L235-L275) does not constrain a separate [Go listener](https://github.com/wailsapp/wails/blob/457bf210d5eb976ff3726c8629f7725575163307/v2/pkg/runtime/draganddrop.go#L8-L38).

## Bridge and cancellation

The [browser API](https://developer.mozilla.org/en-US/docs/Web/API/Blob/arrayBuffer) provides local access to file bytes. The [current fallback](../frontend/src/inspector.ts) reads a data URL and passes its Base64 payload to Import under the [desktop limits](contracts/desktop-mesh.md#input-routes).

A 24,000,000-byte file expands to 32,000,000 Base64 characters before JSON framing. Enforce the input limit before reading the file and again when decoding it. The viewer receives indexed geometry as JSON. Keep nonfinite floats out of the response.

A JavaScript timeout alone cannot cancel work in Go. Use a Go cancellation context per operation, check it during expensive phases and before publication, and discard stale completions by generation. Serialize dialogs and recheck the model ID after the sheet returns.

## Save a new copy

Cancelling Open or Save returns an empty path and a nil error in [Darwin dialog.go](https://github.com/wailsapp/wails/blob/457bf210d5eb976ff3726c8629f7725575163307/v2/internal/frontend/desktop/darwin/dialog.go#L88-L139). Handle errors first. On empty path preserve the preview and perform no write. The panel returns a path and offers no exclusive-create guarantee.

Suggest a distinct repaired filename and validate the final extension. See the [shared publication code](../internal/mesh/publish.go) and [desktop Save method](../app.go). Stage in the target directory, close, reparse and verify, then publish with `os.Link(temp, destination)`. Remove the temporary name. A precheck alone races. On existence offer another name, even after a Replace confirmation. Fail safely on unsupported filesystems. Never fall back to a replacing rename. Once linked, report success separately from any cleanup warning.

See the [native verification steps](../docs/testing.md#browser-and-webview) for dialog, drop and save checks.
