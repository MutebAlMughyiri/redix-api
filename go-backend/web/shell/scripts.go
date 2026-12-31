// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
)

// lineDragged moves a line the person drags (dragLine): the part beside it takes the pointer's distance from the start or the end, as data-edge
// says in the page's direction, of the box data-within names, between data-least and data-most pixels and leaving the content 320; it is set on
// the shell as the CSS variable data-width and in the View menu's field data-keeps (#161 R10).
const lineDragged = `if (!this.hasPointerCapture(event.pointerId)) return; ` +
	`const box = this.closest(this.dataset.within).getBoundingClientRect(), fromLeft = (this.dataset.edge === 'start') !== (getComputedStyle(this).direction === 'rtl'); ` +
	`const along = fromLeft ? event.clientX - box.left : box.right - event.clientX; ` +
	`const width = Math.round(Math.max(+this.dataset.least, Math.min(+this.dataset.most, box.width - 320, along))); ` +
	`this.closest('.shell').style.setProperty(this.dataset.width, width + 'px'); document.getElementById(this.dataset.keeps).value = width`

// shellKeys is the shell's one keydown handler (see document): Alt+1, Alt+W, / and Esc. It and the lists' handlers below are constants of our own, holding no
// person's data, so the templates write them as trusted script.
const shellKeys = `if (event.altKey && event.code === 'Digit1' && document.getElementById('web.view.sideMenu')) { event.preventDefault(); ` +
	`document.getElementById('web.view.sideMenu').click() } ` +
	`const front = event.altKey && event.code === 'KeyW' && document.querySelector('.tab[aria-selected=true] .close'); ` +
	`if (front) { event.preventDefault(); front.click() } ` +
	`const search = event.key === '/' && !event.target.closest('input, textarea, select, [contenteditable]') && document.querySelector('[id="web.content"] .search-toggle[aria-expanded="false"]'); ` +
	`if (search) { event.preventDefault(); search.click() } ` +
	`const details = document.getElementById('web.details'); ` +
	`if (event.key === 'Escape' && details && details.hasChildNodes() && !document.querySelector(':popover-open, dialog[open]')) { event.preventDefault(); ` +
	closeDetails + `; const shown = document.querySelector('.grid [aria-selected=true]'); if (shown) shown.focus() }`

// closeDetails is the one way the details panel closes - its ✕, a form's Cancel, Esc: it empties the panel and forgets the row the tab in front
// had selected, so the panel stops following it until a row is chosen again (the owner, 23 Nov 2026, findings row 325: "Follow, until closed").
const closeDetails = `document.getElementById('web.details').replaceChildren(); ` +
	`const shut = document.querySelector('.tab[aria-selected=true]'); if (shut && window.selected) delete window.selected[shut.id]`

// selectRow defines select, which marks one row of a list as the selected one and, when the details panel shows it, keeps it as the selection of
// the tab in front, so the panel comes back to it when that tab does (findings row 293); both of a list's handlers start with it. A row that
// opens a tab of its own - an item's report, a periodic report - is not kept, or bringing its list back would open that tab again (findings
// row 326).
const selectRow = `window.selected = window.selected || {}; ` +
	`window.select = window.select || (row => { row.closest('tbody').querySelectorAll('[aria-selected=true]').forEach(other => ` +
	`other.setAttribute('aria-selected', 'false')); row.setAttribute('aria-selected', 'true'); ` +
	`const front = document.querySelector('.tab[aria-selected=true]'), address = row.getAttribute('hx-get'); ` +
	`if (front && address.startsWith('/details/')) window.selected[front.id] = address }); `

// followSelection is the shell's one settle handler (see document): when a tab's content comes from /tab/ - the tab brought to the front, or its
// filters changed -, the row that tab last selected is selected again and shown, so the one details panel always shows what the tab in front
// has selected (the owner, 23 Nov 2026, findings row 293: "one view panel and changed based on selected"). A list redrawn beside the panel
// after a change is not a tab arriving, and the panel keeps what it says.
const followSelection = selectRow + `const path = event.detail.pathInfo && event.detail.pathInfo.requestPath; ` +
	`if (event.target.id !== 'web.content' || !path || !path.startsWith('/tab/')) return; ` +
	`const front = document.querySelector('.tab[aria-selected=true]'), address = front && window.selected[front.id]; ` +
	`const row = address && [...event.target.querySelectorAll('tr[hx-get]')].find(each => each.getAttribute('hx-get') === address); ` +
	`if (row) { select(row); row.click() }`

// ListKeys are a list's own keys, which every list of the shell carries (the base design): a click or Enter shows a row in the details panel;
// Up, Down, Home and End move the selection, and the panel follows it while it is open. Each list's table carries hx-sync="this:queue last"
// beside them, so a held key asks for one row at a time and the panel ends on the row selected (redix-api #232).
const ListKeys = selectRow + `const row = event.target.closest('tr[hx-get]'); if (!row) return; ` +
	`const rows = [...this.querySelectorAll('tr[hx-get]')], at = rows.indexOf(row); ` +
	`if (event.key === 'Enter') { event.preventDefault(); row.click(); return } ` +
	`const next = rows[{ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1}[event.key]]; if (!next) return; ` +
	`event.preventDefault(); next.focus(); if (document.getElementById('web.details').hasChildNodes()) { next.click() } else { select(next) }`

// ListSelects marks the row a click shows as the selected one.
const ListSelects = selectRow + `const row = event.target.closest('tr[hx-get]'); if (row) select(row)`

// failureSaid defines said, which writes in the status bar's failure line why a request after signing in came back refused or failed - the
// permission taken since the page was drawn, the thing gone, no connection (status 0) or the server failing - and hides it again once one
// succeeds (findings row 690). Before signing in there is no line: each form there says its own. sayFailure and fileMade both start with it.
const failureSaid = `window.said = window.said || ((status, succeeded) => { const line = document.getElementById('web.failure'); if (!line) return; ` +
	`line.hidden = succeeded; line.textContent = status === 0 ? line.dataset.noConnection : status === 403 ? line.dataset.forbidden : ` +
	`status === 404 ? line.dataset.notFound : line.dataset.failed }); `

// sayFailure says in the failure line how a request htmx made came back, which htmx swaps nowhere (htmxConfig).
const sayFailure = failureSaid + `said(event.detail.xhr.status, event.detail.successful)`

// fileMade hands a report's file over once the API has made it: the link fetches the file itself and stays busy, its spinner turning, until
// the file is there, as the app's spinner stays until its file arrives (the owner, 30 Dec 2026, redix-api #232); then the browser keeps it
// under the name the API gave it. A refusal or a failure is said in the failure line, and a second click while busy does nothing.
const fileMade = failureSaid + `event.preventDefault(); if (this.getAttribute('aria-busy') === 'true') return; this.setAttribute('aria-busy', 'true'); ` +
	`fetch(this.href).then(answer => { if (!answer.ok) throw answer.status; ` +
	`const named = /filename\*=UTF-8''([^;]+)/.exec(answer.headers.get('Content-Disposition') || ''); ` +
	`return answer.blob().then(file => { const keep = document.createElement('a'); keep.href = URL.createObjectURL(file); ` +
	`keep.download = named ? decodeURIComponent(named[1]) : ''; keep.click(); setTimeout(() => URL.revokeObjectURL(keep.href)); said(200, true) }) }) ` +
	`.catch(status => said(typeof status === 'number' ? status : 0, false)).finally(() => this.removeAttribute('aria-busy'))`

// CompressedAlready are the types gzip leaves as they are whatever their size, both ways: a PDF, a workbook, a ZIP and the pictures a person
// sends, and Word and PowerPoint files, ZIPs inside (the owner, 30 Dec 2026, redix-api #232). The server's gzhttp leaves them out of its answers
// and gzipBodies out of what the page sends; gzhttp's own list leaves only audio, video, JPEG and ZIP types, and would gzip a PDF, a PNG and a
// workbook. Gzip only, as decided for answers on 30 Dec 2026: zstd is off.
var CompressedAlready = []string{"application/pdf", statement.WorkbookType, "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation", "application/zip", "application/x-zip-compressed", "image/jpeg",
	"image/png", "image/webp", "image/gif"}

// gzipBodies is the page's one confirm handler (see document): it sends every request's body by the one rule for gzip both ways, over 1 KB
// gzipped, of 1 KB or less as it is, and holding a file compressed already - a PDF, a workbook, a Word or PowerPoint file, a ZIP, a picture - as
// it is whatever its size (the owner, 30 Dec 2026, redix-api #232). The body keeps the encoding htmx would give it, a form htmx sends as parts
// in parts, any other as name=value pairs; one htmx adds values to or filters (hx-vals, hx-params) goes as htmx sends it, since htmx.values
// leaves those out. The browser's own CompressionStream gzips it while htmx waits, then htmx sends it and handles its answer as every
// request's, the gzip extension the page names defined for that one request alone. A body the browser could not gzip goes as it is, the
// failure logged.
var gzipBodies = `const request = event.detail; const largestPlain = 1024; ` +
	`if (htmx.config.methodsThatUseUrlParams.includes(request.verb) || request.elt.closest('[hx-vals], [hx-params]')) return; ` +
	`const sent = new FormData(); for (const [name, value] of htmx.values(request.elt, request.verb)) sent.append(name, value); ` +
	`const compressedAlready = ['` + strings.Join(CompressedAlready, `', '`) + `']; ` +
	`if ([...sent.values()].some(value => value instanceof File && compressedAlready.includes(value.type))) return; ` +
	`const inParts = request.elt.closest('[hx-encoding]')?.getAttribute('hx-encoding') === 'multipart/form-data'; ` +
	`const form = inParts ? sent : new URLSearchParams(sent); ` +
	`if (!inParts && new Blob([form.toString()]).size <= largestPlain) return; ` +
	`event.preventDefault(); const plain = new Response(form); ` +
	`plain.blob().then(body => body.size <= largestPlain ? request.issueRequest() : ` +
	`new Response(body.stream().pipeThrough(new CompressionStream('gzip'))).blob().then(gzipped => { ` +
	`htmx.defineExtension('gzip', {encodeParameters: () => gzipped, onEvent: (name, configuring) => { if (name === 'htmx:configRequest') ` +
	`Object.assign(configuring.detail.headers, {'Content-Type': plain.headers.get('Content-Type'), 'Content-Encoding': 'gzip'}) }}); ` +
	`try { request.issueRequest() } finally { htmx.removeExtension('gzip') } })) ` +
	`.catch(failure => { console.error(failure); request.issueRequest() })`

// SayNoConnection is what a sign-in form shows when its request never reached the server: its refusal line says the form's no-connection word
// (findings row 386).
const SayNoConnection = `const message = this.querySelector('.refusal'); message.textContent = this.dataset.noConnection; message.hidden = false`

// CountCodeDown counts down, in a code form's CodeTimer line, the minutes its code may still be typed (the owner, 11 Dec 2026); once they are out
// the line says the code has expired, as a refusal, and the form's submit grays until another code's form takes its place. It stops when its line
// is gone. Sign-in and My email both run it (redix-api findings row 508).
const CountCodeDown = `const timer = this.querySelector('[data-seconds]'), ends = Date.now() + timer.dataset.seconds * 1000; ` +
	`const tick = () => { const left = Math.ceil((ends - Date.now()) / 1000); ` +
	`if (left > 0 && timer.isConnected) { timer.textContent = timer.dataset.expiresIn.replace('{0}', Math.floor(left / 60) + ':' + String(left % 60).padStart(2, '0')); return } ` +
	`clearInterval(ticking); if (!timer.isConnected) return; ` +
	`timer.textContent = timer.dataset.expired; timer.className = 'refusal'; this.querySelector('[type="submit"]').disabled = true }; ` +
	`const ticking = setInterval(tick, 1000); tick()`

// FoldGroup folds a category's row open onto its items, or shut, on a side's item reports (the owner's redesign, 23 Nov 2026); FoldKeys does it
// for Enter and Space.
const FoldGroup = `const group = this.closest('tbody'); group.toggleAttribute('data-open'); this.setAttribute('aria-expanded', group.hasAttribute('data-open'))`

// FoldKeys folds a category's row open or shut from the keyboard, as FoldGroup does for a click: Enter and Space click it.
const FoldKeys = `if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); this.click() }`
