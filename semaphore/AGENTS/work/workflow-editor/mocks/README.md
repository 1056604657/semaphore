# Workflow editor test scripts

The scripts in `workflow-editor/` use the local [workflow test environment](../../../tools/wf-stand/README.md).
See [editor architecture](../editor-architecture.md) for the design decisions.
The browser checks use Playwright with `NODE_PATH` and the Chrome channel.
Keep generated screenshots outside the source tree.

## Scripts

| Script | Does | Needs |
| --- | --- | --- |
| `seed-wf.sh` | Seeds five templates (one with an XSS name), the "Release" workflow with positions, the position-less "Nightly checks" (with a `<script>` note), starts one Release run; writes ids to `/tmp/semaphore-stand/wf-ids.txt`. Idempotent for templates. | Running stand, repository 1 and inventory 1 in project 1. |
| `shoot-wf.cjs` | Editor/run/legacy/empty screenshots in light and dark; output `OUT` (default `/tmp/semaphore-stand/shots-wf`), `RUN` selects the run id. | `wf-ids.txt`. |
| `interact-wf.cjs` | 16 PASS/FAIL checks on the editor: quick-add from the port, palette click, drag connect, cycle guard, pill condition change, snap, Delete, undo/redo round trip, problem badge + disabled Save, leave guard. Exits 1 on any FAIL or page error. | `wf-ids.txt`. Mutates the Release workflow in the browser but does not save. |
| `approve-wf.cjs` | Approve inside the card, delay countdown ticks, viewport survives polling, task log opens on click. | `/tmp/semaphore-stand/wf3.txt` with `<workflow id> <run id>` of a run waiting at an approval — seeded by hand, not by `seed-wf.sh`. |
| `keys-wf.cjs` | Keyboard pan/zoom/fit/reset in the editor and the run view; asserts no effect while typing in the properties panel. | `wf-ids.txt`, run 2 of Release. |
| `shoot-inputs.cjs` | Captures input mapping screenshots and runs 7 PASS/FAIL checks (checkbox state, mapping rows, hint line, by_name chips with a matched output, output count on a card, Outputs panel in the task dialog). `--dark` for the dark theme; `WF` (default 9, explicit workflow), `WF_BYNAME` (default 1), `OUT` (default `/tmp/semaphore-stand/shots-inputs`). Edges are selected by a dispatched `mousedown` on the path — a real click lands on the condition pill. | `AGENTS/tools/wf-stand/seed-outputs.sh` seeded, a finished run of the current revision of both workflows (`run.sh 9`, `run.sh 1`) for the key hints. |
| `interact-inputs.cjs` | 10 PASS/FAIL checks of the inputs round trip on workflow `WF` (default 12): select the explicit edge, not dirty before editing, type a key, dirty, explicit icon on the pill, Save → API shows the pair, uncheck → by_name chips, Save → fields gone, original graph restored by PUT. Exits 1 on any FAIL or page error. | Running stand with the seeded project; mutates workflow 12 and restores it. |
| `shoot-nodes.cjs` | Crops one card per node kind (task hovered with the "+", approval, delay, note) with edge pills hidden and zoom 1; source of `docs/static/assets/workflow-node-*.webp`. | `WF` env = id of the "Docs node kinds" workflow on the stand (default 4). |
| `make-hotkeys-svg.py <out.svg>` | Generates the keyboard cheat-sheet `docs/static/assets/workflow-hotkeys.svg`; edit `COLUMNS` and re-run when a shortcut changes. | Python 3 only. |
