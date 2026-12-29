// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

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

// listKeys are a list's own keys, which every list of the shell carries (the base design): a click or Enter shows a row in the details panel;
// Up, Down, Home and End move the selection, and the panel follows it while it is open.
const listKeys = selectRow + `const row = event.target.closest('tr[hx-get]'); if (!row) return; ` +
	`const rows = [...this.querySelectorAll('tr[hx-get]')], at = rows.indexOf(row); ` +
	`if (event.key === 'Enter') { event.preventDefault(); row.click(); return } ` +
	`const next = rows[{ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1}[event.key]]; if (!next) return; ` +
	`event.preventDefault(); next.focus(); if (document.getElementById('web.details').hasChildNodes()) { next.click() } else { select(next) }`

// listSelects marks the row a click shows as the selected one.
const listSelects = selectRow + `const row = event.target.closest('tr[hx-get]'); if (row) select(row)`

// sayFailure writes in the status bar's failure line why a request after signing in came back refused or failed, which htmx swaps nowhere
// (htmxConfig) - the permission taken since the page was drawn, the thing gone, no connection or the server failing - and hides it again once one
// succeeds (findings row 690). Before signing in there is no line: each form there says its own.
const sayFailure = `const line = document.getElementById('web.failure'), status = event.detail.xhr.status; if (!line) return; ` +
	`line.hidden = event.detail.successful; line.textContent = status === 0 ? line.dataset.noConnection : status === 403 ? line.dataset.forbidden : ` +
	`status === 404 ? line.dataset.notFound : line.dataset.failed`

// sayNoConnection is what a sign-in form shows when its request never reached the server: its refusal line says the form's no-connection word
// (findings row 386).
const sayNoConnection = `const message = this.querySelector('.refusal'); message.textContent = this.dataset.noConnection; message.hidden = false`

// countCodeDown counts down, in a code form's codeTimer line, the minutes its code may still be typed (the owner, 11 Dec 2026); once they are out
// the line says the code has expired, as a refusal, and the form's submit grays until another code's form takes its place. It stops when its line
// is gone. Sign-in and My email both run it (redix-api findings row 508).
const countCodeDown = `const timer = this.querySelector('[data-seconds]'), ends = Date.now() + timer.dataset.seconds * 1000; ` +
	`const tick = () => { const left = Math.ceil((ends - Date.now()) / 1000); ` +
	`if (left > 0 && timer.isConnected) { timer.textContent = timer.dataset.expiresIn.replace('{0}', Math.floor(left / 60) + ':' + String(left % 60).padStart(2, '0')); return } ` +
	`clearInterval(ticking); if (!timer.isConnected) return; ` +
	`timer.textContent = timer.dataset.expired; timer.className = 'refusal'; this.querySelector('[type="submit"]').disabled = true }; ` +
	`const ticking = setInterval(tick, 1000); tick()`

// foldGroup folds a category's row open onto its items, or shut, on a side's item reports (the owner's redesign, 23 Nov 2026); foldKeys does it
// for Enter and Space.
const foldGroup = `const group = this.closest('tbody'); group.toggleAttribute('data-open'); this.setAttribute('aria-expanded', group.hasAttribute('data-open'))`

const foldKeys = `if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); this.click() }`
