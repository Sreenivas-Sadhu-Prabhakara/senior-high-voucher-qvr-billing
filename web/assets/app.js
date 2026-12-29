/* Senior-High Voucher (QVR) Billing & Liquidation Desk — the local interface.
 *
 * Every rule — the lower-of-fees-and-maximum pricing, the ESC entry-year rate,
 * the rejection flags, the DRAFT stamp — lives in the Go package behind /api.
 * This file reads the answers and draws them; it works nothing out for itself,
 * so there is no second copy of the pricing logic to drift out of step.
 *
 * The page is built with createElement and textContent, never innerHTML: a
 * pupil's name or a note is whatever the operator typed, and it goes into the
 * page as text, never as markup, and never through an inline style the strict
 * content policy would block. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  // lab tags a table cell with the column heading, so each row can stack under
  // its own labels on a phone (the money columns must never scroll out of sight).
  function lab(node, label) { node.setAttribute("data-label", label); return node; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var v = params[key];
      if (v === undefined || v === null || v === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(v));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* ---------- money ---------- */
  // Centavos to a peso string that reads back through the Go parser unchanged:
  // international thousands grouping and exactly two decimal places.
  function fmtCentavos(c) {
    var neg = c < 0, n = Math.abs(c);
    var whole = Math.floor(n / 100), frac = n % 100;
    var grouped = String(whole).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    return (neg ? "-" : "") + grouped + "." + (frac < 10 ? "0" + frac : String(frac));
  }
  function peso(c) { return "\u20b1" + fmtCentavos(c); }

  /* ---------- state ---------- */
  var state = null;
  var editingDocs = [];

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "billing") loadBilling();
    if (name === "roster") loadRoster();
    if (name === "rates") drawRates();
    if (name === "periods") drawPeriods();
    if (name === "school") drawSchool();
  }
  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- small builders ---------- */
  function fillSelect(select, options, keep) {
    var previous = keep ? select.value : null;
    clear(select);
    options.forEach(function (o) {
      var node = document.createElement("option");
      node.value = o[0];
      node.textContent = o[1];
      select.appendChild(node);
    });
    if (previous !== null) {
      for (var i = 0; i < select.options.length; i++) {
        if (select.options[i].value === previous) { select.value = previous; return; }
      }
    }
  }
  function programOptions(withAll) {
    var out = withAll ? [["", "All"]] : [];
    (state.programs || []).forEach(function (p) { out.push([p.value, p.label]); });
    return out;
  }
  function locationOptions() {
    return (state.locations || []).map(function (l) { return [l.value, l.label]; });
  }
  function yearOptions(withAll) {
    var out = withAll ? [["", "All"]] : [];
    (state.schoolYears || []).forEach(function (y) { if (y) out.push([y, y]); });
    return out;
  }
  function flagChip(f) {
    var node = el("span", "chip " + (f.severity === "reject" ? "red" : "amber"), f.message);
    node.title = f.rule || "";
    return node;
  }

  /* ---------- billing & liquidation ---------- */
  function drawCounts(host, summary) {
    clear(host);
    [
      ["Billable", summary.billable, "green"],
      ["Not billable", summary.notBillable, "red"],
      ["Cannot price", summary.cannotPrice, "amber"],
      ["Total claimable", peso(summary.total), "green wide"]
    ].forEach(function (row) {
      var card = el("div", "c " + row[2]);
      card.appendChild(el("div", "n", row[1]));
      card.appendChild(el("div", "l", row[0]));
      host.appendChild(card);
    });
  }

  function loadBilling() {
    var sel = byId("billing-period");
    var id = sel.value;
    if (!id) {
      byId("billable-empty").hidden = false;
      byId("billable-table").querySelector("tbody").replaceChildren();
      clear(byId("rejected-body"));
      clear(byId("billing-counts"));
      clear(byId("billing-draft"));
      byId("billing-deadline").textContent = "Add a billing period under the Billing periods tab to start.";
      return;
    }
    byId("packet-download").setAttribute("href", "api/packet.csv" + query({ period: id }));
    api("GET", "api/claims" + query({ period: id })).then(drawBilling).catch(fail);
  }

  function drawBilling(data) {
    drawCounts(byId("billing-counts"), data.summary);

    var dl = byId("billing-deadline");
    clear(dl);
    if (data.period) {
      var p = data.period;
      dl.appendChild(el("span", null, "Create statements by "));
      dl.appendChild(el("strong", "deadline", p.createBy || "not set"));
      dl.appendChild(el("span", null, " · submit to PEAC by "));
      dl.appendChild(el("strong", "deadline", p.submitBy || "not set"));
      var stateLabel = { none: "no dates set", upcoming: "upcoming", createPast: "statement deadline passed", past: "submission deadline passed" }[data.periodState];
      var tone = data.periodState === "past" ? "red" : data.periodState === "createPast" ? "amber" : "";
      dl.appendChild(el("span", "basis " + tone, stateLabel));
      if (!p.confirmed) dl.appendChild(el("span", "basis amber", "deadlines unverified — check current rules"));
    }

    var draft = byId("billing-draft");
    clear(draft);
    if (data.summary.draft) {
      var banner = el("div", "verdict no");
      banner.appendChild(el("p", "k", "Status"));
      banner.appendChild(el("p", "v", "DRAFT — not for filing"));
      banner.appendChild(el("p", "sub", "An amount this packet rests on has not been confirmed against the current DepEd order. Confirm every rate line it uses under the Rates tab."));
      var list = el("ul", "reasons");
      (data.summary.draftReasons || []).forEach(function (r) { list.appendChild(el("li", null, r)); });
      if (list.childNodes.length) banner.appendChild(list);
      draft.appendChild(banner);
    } else if (data.summary.billable > 0) {
      var ok = el("div", "verdict yes");
      ok.appendChild(el("p", "k", "Status"));
      ok.appendChild(el("p", "v", "Every amount used is confirmed"));
      ok.appendChild(el("p", "sub", "Still check the column layout against the current prescribed PEAC/DepEd form before filing — the packet uses this tool's own layout."));
      draft.appendChild(ok);
    }

    var body = byId("billable-table").querySelector("tbody");
    clear(body);
    var billable = data.claims.filter(function (c) { return c.billable; });
    byId("billable-empty").hidden = billable.length > 0;
    billable.forEach(function (c) {
      var b = c.beneficiary, tr = el("tr");
      var name = lab(el("td", "rich"), "Grantee");
      name.appendChild(el("strong", null, displayName(b)));
      name.appendChild(el("span", "sub2", b.program === "esc" ? "ESC" : "Voucher"));
      tr.appendChild(name);
      tr.appendChild(lab(el("td", "mono", b.lrn || "—"), "LRN"));
      tr.appendChild(lab(el("td", null, b.category || "—"), "Category"));
      tr.appendChild(lab(el("td", "mono", c.rateYear + (c.rateFromEntry ? " (entry)" : "")), "Rate year"));
      tr.appendChild(lab(el("td", "num mono", peso(b.actualFees)), "Actual fees"));
      tr.appendChild(lab(el("td", "num mono", peso(c.maxAmount)), "Maximum"));
      tr.appendChild(lab(el("td", "num mono strong-num", peso(c.claimable)), "Claimable"));
      var checks = lab(el("td", "checks rich"), "Checks");
      c.flags.forEach(function (f) { checks.appendChild(flagChip(f)); });
      if (!c.flags.length) checks.appendChild(el("span", "ok-tick", "ok"));
      tr.appendChild(checks);
      body.appendChild(tr);
    });

    drawRejected(byId("rejected-body"), data.claims.filter(function (c) { return !c.billable; }));
  }

  function drawRejected(host, claims) {
    clear(host);
    if (!claims.length) {
      host.appendChild(el("p", "empty", "Nothing excluded — every grantee for this period is billable."));
      return;
    }
    claims.forEach(function (c) {
      var card = el("div", "reject-card");
      var head = el("div", "head");
      head.appendChild(el("span", "name", displayName(c.beneficiary)));
      head.appendChild(el("span", "basis " + (c.priceable ? "" : "amber"), c.priceable ? "rejected" : "cannot be priced"));
      card.appendChild(head);
      var list = el("ul");
      c.flags.filter(function (f) { return f.severity === "reject"; }).forEach(function (f) {
        var li = el("li", "r", f.message);
        if (f.rule) li.appendChild(el("span", "rule", "Rule: " + f.rule));
        list.appendChild(li);
      });
      card.appendChild(list);
      appendLookAlikes(card, c.lookAlikes);
      host.appendChild(card);
    });
  }

  function appendLookAlikes(host, lookAlikes) {
    if (!lookAlikes || !lookAlikes.length) return;
    var warn = el("p", "lookalike", "Possible duplicate:");
    lookAlikes.forEach(function (la) {
      warn.appendChild(el("span", "la", la.name + " (" + la.reason + (la.lrn ? ", LRN " + la.lrn : "") + ")"));
    });
    host.appendChild(warn);
  }

  byId("billing-period").addEventListener("change", loadBilling);
  byId("packet-print").addEventListener("click", function () { window.print(); });

  /* ---------- roster ---------- */
  function loadRoster() {
    var params = { program: byId("roster-program").value, schoolYear: byId("roster-year").value };
    api("GET", "api/claims" + query(params)).then(drawRoster).catch(fail);
  }
  function drawRoster(data) {
    drawCounts(byId("roster-counts"), data.summary);
    var body = byId("roster-table").querySelector("tbody");
    clear(body);
    byId("roster-empty").hidden = data.claims.length > 0;
    data.claims.forEach(function (c) {
      var b = c.beneficiary, tr = el("tr", c.billable ? null : "gone");
      var name = lab(el("td", "rich"), "Grantee");
      name.appendChild(el("strong", null, displayName(b)));
      if (b.lrn) name.appendChild(el("span", "sub2", "LRN " + b.lrn));
      if (c.lookAlikes && c.lookAlikes.length) name.appendChild(el("span", "sub2 warn-text", "look-alike: " + c.lookAlikes[0].reason));
      tr.appendChild(name);
      tr.appendChild(lab(el("td", null, b.program === "esc" ? "ESC" : "Voucher"), "Programme"));
      tr.appendChild(lab(el("td", "mono", b.schoolYear), "Year"));
      tr.appendChild(lab(el("td", "num mono", c.priceable ? peso(c.claimable) : "—"), "Claimable"));
      var st = lab(el("td"), "Status");
      st.appendChild(el("span", "chip " + (c.billable ? "green" : c.priceable ? "red" : "amber"),
        c.billable ? "billable" : c.priceable ? "rejected" : "cannot price"));
      tr.appendChild(st);
      var acts = el("td", "acts rich");
      var edit = el("button", null, "Edit"); edit.type = "button";
      edit.addEventListener("click", function () { loadIntoForm(b); });
      acts.appendChild(edit);
      var rm = el("button", "danger", "Remove"); rm.type = "button";
      rm.addEventListener("click", function () { removeBeneficiary(b); });
      acts.appendChild(rm);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
  }
  function removeBeneficiary(b) {
    api("DELETE", "api/beneficiary" + query({ id: b.id })).then(function () {
      flash("Removed " + displayName(b) + ".", "ok");
      return refresh().then(loadRoster);
    }).catch(fail);
  }
  byId("roster-program").addEventListener("change", loadRoster);
  byId("roster-year").addEventListener("change", loadRoster);

  function displayName(b) {
    var last = (b.lastName || "").trim(), first = (b.firstName || "").trim();
    if (last && first) return last + ", " + first;
    return last || first || "(no name)";
  }

  /* ---------- grantee form ---------- */
  function drawDocs() {
    var host = byId("g-docs");
    clear(host);
    if (!editingDocs.length) {
      host.appendChild(el("p", "empty", "No document lines. Add the evidence PEAC asks you for."));
      return;
    }
    editingDocs.forEach(function (doc, index) {
      var row = el("div", "doc-row");
      var label = el("label");
      var box = document.createElement("input");
      box.type = "checkbox";
      box.checked = !!doc.present;
      box.addEventListener("change", function () { editingDocs[index].present = box.checked; });
      label.appendChild(box);
      label.appendChild(el("span", null, doc.name));
      row.appendChild(label);
      var drop = el("button", "linkbtn", "remove"); drop.type = "button";
      drop.addEventListener("click", function () { editingDocs.splice(index, 1); drawDocs(); });
      row.appendChild(drop);
      host.appendChild(row);
    });
  }
  byId("g-doc-add").addEventListener("click", function () {
    var name = byId("g-doc-name").value.trim();
    if (!name) { flash("Type a document name first.", "bad"); return; }
    editingDocs.push({ name: name, present: false });
    byId("g-doc-name").value = "";
    drawDocs();
  });

  byId("g-program").addEventListener("change", function () {
    // For a NEW grantee, load the default working checklist for the programme.
    if (byId("g-id").value) return;
    var defaults = (state.defaultDocs || {})[byId("g-program").value] || [];
    editingDocs = defaults.map(function (d) { return { name: d.name, present: false }; });
    drawDocs();
  });

  function loadIntoForm(b) {
    byId("g-id").value = b.id || "";
    byId("g-program").value = b.program || "voucher";
    byId("g-lrn").value = b.lrn || "";
    byId("g-last").value = b.lastName || "";
    byId("g-first").value = b.firstName || "";
    byId("g-grade").value = b.gradeLevel || "";
    byId("g-category").value = b.category || "";
    byId("g-location").value = b.location || (state.school && state.school.location) || "elsewhere";
    byId("g-year").value = b.schoolYear || "";
    byId("g-entry").value = b.entryYear || "";
    byId("g-fees").value = b.actualFees ? fmtCentavos(b.actualFees) : "";
    byId("g-enrolled").checked = !!b.enrolled;
    byId("g-retained").checked = !!b.retained;
    byId("g-notes").value = b.notes || "";
    editingDocs = (b.documents || []).map(function (d) { return { name: d.name, present: !!d.present }; });
    drawDocs();
    clear(byId("g-preview"));
    show("grantee");
    window.scrollTo(0, 0);
  }

  byId("grantee-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var payload = {
      id: byId("g-id").value,
      program: byId("g-program").value,
      lrn: byId("g-lrn").value,
      lastName: byId("g-last").value,
      firstName: byId("g-first").value,
      gradeLevel: byId("g-grade").value,
      category: byId("g-category").value,
      location: byId("g-location").value,
      schoolYear: byId("g-year").value.trim(),
      entryYear: byId("g-entry").value.trim(),
      // Sent as a string so the Go parser validates the grouping; never a float.
      actualFees: byId("g-fees").value.trim(),
      enrolled: byId("g-enrolled").checked,
      retained: byId("g-retained").checked,
      documents: editingDocs.map(function (d) { return { name: d.name, present: !!d.present }; }),
      notes: byId("g-notes").value
    };
    api("PUT", "api/beneficiary", payload).then(function (claim) {
      flash("Saved " + displayName(claim.beneficiary) + ".", "ok");
      byId("g-id").value = claim.beneficiary.id;
      drawPreview(claim);
      return refresh();
    }).catch(fail);
  });

  byId("grantee-form").addEventListener("reset", function () {
    editingDocs = [];
    window.setTimeout(function () {
      byId("g-id").value = "";
      byId("g-program").dispatchEvent(new Event("change"));
      clear(byId("g-preview"));
    }, 0);
  });

  function drawPreview(claim) {
    var host = byId("g-preview");
    clear(host);
    var box = el("div", "verdict " + (claim.billable ? "yes" : claim.priceable ? "no" : "unknown"));
    box.appendChild(el("p", "k", "This grantee's claim"));
    box.appendChild(el("p", "v", claim.priceable ? peso(claim.claimable) : "cannot be priced"));
    box.appendChild(el("p", "sub", claim.priceable
      ? ("Lower of your fees " + peso(claim.beneficiary.actualFees) + " and the maximum " + peso(claim.maxAmount) + ".")
      : "Supply the missing maximum or fees before this can be billed."));
    var list = el("ul", "reasons");
    claim.flags.forEach(function (f) {
      var li = el("li");
      li.appendChild(el("span", "what", f.severity === "reject" ? "Blocks billing" : "Check"));
      li.appendChild(document.createTextNode(" — " + f.message));
      if (f.rule) li.appendChild(el("span", "where", "Rule: " + f.rule));
      list.appendChild(li);
    });
    appendLookAlikes(box, claim.lookAlikes);
    if (list.childNodes.length) box.appendChild(list);
    host.appendChild(box);
  }

  /* ---------- rates ---------- */
  function drawRates() {
    var host = byId("rates-body");
    clear(host);
    (state.rates || []).forEach(function (line) {
      var card = el("div", "rate-card" + (line.confirmed ? " confirmed" : " unverified"));
      var head = el("div", "head");
      head.appendChild(el("span", "name", (line.program === "esc" ? "ESC" : "Voucher") + " · " + line.schoolYear));
      head.appendChild(el("span", "basis " + (line.confirmed ? "statute" : "convention"),
        line.confirmed ? "confirmed" : "UNVERIFIED — check current rules"));
      card.appendChild(head);
      if (line.gradeNote) card.appendChild(el("p", "auth", line.gradeNote));
      card.appendChild(el("p", "auth", "Categories: " + (line.categories && line.categories.length ? line.categories.join(", ") : "all")));

      var grid = el("div", "rate-grid");
      [["Metro Manila", "ncr"], ["Other HUC", "huc"], ["Elsewhere", "elsewhere"]].forEach(function (pair) {
        var f = el("div", "field");
        f.appendChild(el("label", null, pair[0]));
        var wrap = el("div", "inp has-pre");
        wrap.appendChild(el("span", "pre", "\u20b1"));
        var inp = document.createElement("input");
        inp.type = "text"; inp.value = fmtCentavos(line[pair[1]]); inp.setAttribute("data-k", pair[1]);
        inp.setAttribute("aria-label", pair[0] + " maximum, pesos");
        wrap.appendChild(inp); f.appendChild(wrap); grid.appendChild(f);
      });
      card.appendChild(grid);
      if (line.source) card.appendChild(el("p", "src", "Source: " + line.source + (line.effectiveNote ? " · " + line.effectiveNote : "")));

      var btns = el("div", "btnrow");
      var saveBtn = el("button", "btn ghost", "Save amounts"); saveBtn.type = "button";
      saveBtn.addEventListener("click", function () {
        var updated = Object.assign({}, line);
        grid.querySelectorAll("input[data-k]").forEach(function (inp) { updated[inp.getAttribute("data-k")] = inp.value.trim(); });
        api("PUT", "api/rate", updated).then(function () { flash("Rate saved.", "ok"); return refresh().then(drawRates); }).catch(fail);
      });
      btns.appendChild(saveBtn);
      var confirmBtn = el("button", "btn " + (line.confirmed ? "ghost" : "primary"), line.confirmed ? "Mark unverified" : "Confirm this amount");
      confirmBtn.type = "button";
      confirmBtn.addEventListener("click", function () {
        api("POST", "api/rate/confirm" + query({ id: line.id, confirmed: line.confirmed ? "false" : "true" }))
          .then(function () { flash(line.confirmed ? "Marked unverified." : "Confirmed.", "ok"); return refresh().then(drawRates); }).catch(fail);
      });
      btns.appendChild(confirmBtn);
      var del = el("button", "btn ghost danger", "Delete"); del.type = "button";
      del.addEventListener("click", function () {
        api("DELETE", "api/rate" + query({ id: line.id })).then(function () { flash("Rate line deleted.", "ok"); return refresh().then(drawRates); }).catch(fail);
      });
      btns.appendChild(del);
      card.appendChild(btns);
      host.appendChild(card);
    });
    if (!(state.rates || []).length) host.appendChild(el("p", "empty", "No rate lines. Add one below."));
  }

  byId("rate-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var cats = byId("r-cats").value.split(",").map(function (s) { return s.trim(); }).filter(Boolean);
    api("PUT", "api/rate", {
      program: byId("r-program").value,
      schoolYear: byId("r-year").value.trim(),
      categories: cats,
      gradeNote: byId("r-note").value,
      ncr: byId("r-ncr").value.trim() || "0",
      huc: byId("r-huc").value.trim() || "0",
      elsewhere: byId("r-else").value.trim() || "0",
      source: byId("r-source").value,
      effectiveNote: "",
      confirmed: false
    }).then(function () {
      flash("Rate line added, unverified. Confirm it once checked.", "ok");
      byId("rate-form").reset();
      return refresh().then(drawRates);
    }).catch(fail);
  });

  /* ---------- periods ---------- */
  function drawPeriods() {
    var host = byId("periods-body");
    clear(host);
    (state.periods || []).forEach(function (p) {
      var card = el("div", "rate-card" + (p.confirmed ? " confirmed" : " unverified"));
      var head = el("div", "head");
      head.appendChild(el("span", "name", p.label || ((p.program === "esc" ? "ESC" : "Voucher") + " " + p.schoolYear)));
      head.appendChild(el("span", "basis " + (p.confirmed ? "statute" : "convention"), p.confirmed ? "confirmed" : "UNVERIFIED — check current rules"));
      card.appendChild(head);
      card.appendChild(el("p", "auth", (p.program === "esc" ? "ESC grant" : "SHS voucher") + " · school year " + p.schoolYear));

      var grid = el("div", "row2");
      [["Create statements by", "createBy"], ["Submit to PEAC by", "submitBy"]].forEach(function (pair) {
        var f = el("div", "field");
        f.appendChild(el("label", null, pair[0]));
        var wrap = el("div", "inp");
        var inp = document.createElement("input");
        inp.type = "date"; inp.value = p[pair[1]] || ""; inp.setAttribute("data-k", pair[1]);
        inp.setAttribute("aria-label", pair[0]);
        wrap.appendChild(inp); f.appendChild(wrap); grid.appendChild(f);
      });
      card.appendChild(grid);
      if (p.source) card.appendChild(el("p", "src", "Source: " + p.source));

      var btns = el("div", "btnrow");
      var saveBtn = el("button", "btn ghost", "Save dates"); saveBtn.type = "button";
      saveBtn.addEventListener("click", function () {
        var updated = Object.assign({}, p);
        grid.querySelectorAll("input[data-k]").forEach(function (inp) { updated[inp.getAttribute("data-k")] = inp.value; });
        api("PUT", "api/period", updated).then(function () { flash("Period saved.", "ok"); return refresh().then(drawPeriods); }).catch(fail);
      });
      btns.appendChild(saveBtn);
      var confirmBtn = el("button", "btn " + (p.confirmed ? "ghost" : "primary"), p.confirmed ? "Mark unverified" : "Confirm these dates");
      confirmBtn.type = "button";
      confirmBtn.addEventListener("click", function () {
        api("POST", "api/period/confirm" + query({ id: p.id, confirmed: p.confirmed ? "false" : "true" }))
          .then(function () { flash("Updated.", "ok"); return refresh().then(drawPeriods); }).catch(fail);
      });
      btns.appendChild(confirmBtn);
      var del = el("button", "btn ghost danger", "Delete"); del.type = "button";
      del.addEventListener("click", function () {
        api("DELETE", "api/period" + query({ id: p.id })).then(function () { flash("Period deleted.", "ok"); return refresh().then(drawPeriods); }).catch(fail);
      });
      btns.appendChild(del);
      card.appendChild(btns);
      host.appendChild(card);
    });
    if (!(state.periods || []).length) host.appendChild(el("p", "empty", "No billing periods. Add one below."));
  }

  byId("period-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "api/period", {
      label: byId("p-label").value,
      program: byId("p-program").value,
      schoolYear: byId("p-year").value.trim(),
      createBy: byId("p-create").value,
      submitBy: byId("p-submit").value,
      source: byId("p-source").value,
      confirmed: false
    }).then(function () {
      flash("Billing period added.", "ok");
      byId("period-form").reset();
      return refresh().then(drawPeriods);
    }).catch(fail);
  });

  /* ---------- school ---------- */
  function drawSchool() {
    var s = state.school || {};
    byId("s-name").value = s.name || "";
    byId("s-id").value = s.depedSchoolId || "";
    byId("s-location").value = s.location || "elsewhere";
    byId("s-note").value = s.note || "";
    byId("data-file-full").textContent = state.dataFile || "";
  }
  byId("school-save").addEventListener("click", function () {
    api("PUT", "api/school", {
      name: byId("s-name").value,
      depedSchoolId: byId("s-id").value,
      location: byId("s-location").value,
      note: byId("s-note").value
    }).then(function (fresh) {
      state = fresh;
      flash("School details saved.", "ok");
      populateSelects();
      drawSchool();
    }).catch(fail);
  });

  /* ---------- wiring ---------- */
  function populateSelects() {
    fillSelect(byId("g-program"), programOptions(false), true);
    fillSelect(byId("g-location"), locationOptions(), true);
    fillSelect(byId("r-program"), programOptions(false), true);
    fillSelect(byId("p-program"), programOptions(false), true);
    fillSelect(byId("s-location"), locationOptions(), true);
    fillSelect(byId("roster-program"), programOptions(true), true);
    fillSelect(byId("roster-year"), yearOptions(true), true);

    var periodOpts = (state.periods || []).map(function (p) {
      return [p.id, (p.label || ((p.program === "esc" ? "ESC" : "Voucher") + " " + p.schoolYear))];
    });
    fillSelect(byId("billing-period"), periodOpts.length ? periodOpts : [["", "— no billing period yet —"]], true);
  }

  function refresh() {
    return api("GET", "api/state").then(function (fresh) {
      state = fresh;
      populateSelects();
      return null;
    });
  }

  api("GET", "api/state").then(function (fresh) {
    state = fresh;
    populateSelects();
    // Default the grantee location and school year to the school's and today's.
    if (state.school && state.school.location) byId("g-location").value = state.school.location;
    byId("g-program").dispatchEvent(new Event("change"));
    loadBilling();
  }).catch(function (err) {
    flash("The tool could not be reached: " + (err.message || err), "bad");
  });
})();
