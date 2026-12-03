(function () {
  const esc = s => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

  function inline(s) {
    const keep = [];
    const hold = h => { keep.push(h); return "\u0000" + (keep.length - 1) + "\u0000"; };
    const open = u => hold('<a href="' + u + '" target="_blank" rel="noopener">');
    s = String(s).replace(/\u0000/g, "");
    s = s.replace(/`([^`]+)`/g, (_, c) => hold("<code>" + esc(c) + "</code>"));
    s = esc(s);
    s = s.replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, (_, t, u) => open(u) + t.replace(/https?:\/\//g, m => hold(m)) + hold("</a>"));
    s = s.replace(/(^|[\s(])(https?:\/\/[^\s<)\u0000]+)/g, (_, pre, u) => pre + open(u) + hold(u) + hold("</a>"));
    s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
    s = s.replace(/(^|[^*])\*([^*\s][^*]*)\*/g, "$1<em>$2</em>");
    s = s.replace(/~~([^~]+)~~/g, "<del>$1</del>");
    return s.replace(/\u0000(\d+)\u0000/g, (_, i) => keep[+i] ?? "");
  }

  function table(rows) {
    const cells = r => r.trim().replace(/^\||\|$/g, "").split("|").map(c => c.trim());
    const head = cells(rows[0]);
    let h = "<div class=\"tbl\"><table><thead><tr>" + head.map(c => "<th>" + inline(c) + "</th>").join("") + "</tr></thead><tbody>";
    for (const r of rows.slice(2)) h += "<tr>" + cells(r).map(c => "<td>" + inline(c).replace(/&lt;br\s*\/?&gt;/g, "<br>") + "</td>").join("") + "</tr>";
    return h + "</tbody></table></div>";
  }

  window.md = function (src) {
    const lines = String(src ?? "").replace(/[\r\u0000]/g, "").split("\n");
    let out = "", i = 0;
    while (i < lines.length) {
      const l = lines[i];
      const fence = l.match(/^```(\w*)/);
      if (fence) {
        const buf = [];
        i++;
        while (i < lines.length && !/^```/.test(lines[i])) buf.push(lines[i++]);
        i++;
        const code = "<pre><code>" + esc(buf.join("\n")) + "</code></pre>";
        out += fence[1] === "mermaid" ? '<div class="mmd">' + code + "</div>" : code;
        continue;
      }
      if (/^\s*\|.*\|\s*$/.test(l) && i + 1 < lines.length && /^\s*\|?\s*:?-{2,}/.test(lines[i + 1])) {
        const buf = [];
        while (i < lines.length && /^\s*\|.*\|\s*$/.test(lines[i])) buf.push(lines[i++]);
        out += table(buf);
        continue;
      }
      const h = l.match(/^(#{1,4})\s+(.*)/);
      if (h) { out += `<h${h[1].length + 1}>${inline(h[2])}</h${h[1].length + 1}>`; i++; continue; }
      if (/^\s*([-*_])\s*\1\s*\1\s*$/.test(l)) { out += "<hr>"; i++; continue; }
      if (/^>\s?/.test(l)) {
        const buf = [];
        while (i < lines.length && /^>\s?/.test(lines[i])) buf.push(lines[i++].replace(/^>\s?/, ""));
        out += "<blockquote>" + window.md(buf.join("\n")) + "</blockquote>";
        continue;
      }
      const li = l.match(/^\s*([-*+]|\d+[.)])\s+(.*)/);
      if (li) {
        const ordered = /\d/.test(li[1]);
        let buf = "";
        while (i < lines.length) {
          const m = lines[i].match(/^(\s*)([-*+]|\d+[.)])\s+(.*)/);
          if (!m) {
            if (/^\s{2,}\S/.test(lines[i])) { buf += " " + inline(lines[i].trim()); i++; continue; }
            break;
          }
          let t = m[3], box = "";
          const cb = t.match(/^\[([ xX])\]\s+(.*)/);
          if (cb) { box = `<input type="checkbox" disabled ${cb[1] !== " " ? "checked" : ""}> `; t = cb[2]; }
          buf += (buf ? "</li>" : "") + `<li${m[1].length >= 2 ? ' class="sub"' : ""}>` + box + inline(t);
          i++;
        }
        out += (ordered ? "<ol>" : "<ul>") + buf + "</li>" + (ordered ? "</ol>" : "</ul>");
        continue;
      }
      if (!l.trim()) { i++; continue; }
      const buf = [inline(lines[i++])];
      while (i < lines.length && lines[i].trim() && !/^(```|#{1,4}\s|>|\s*([-*+]|\d+[.)])\s)/.test(lines[i]) && !/^\s*\|.*\|\s*$/.test(lines[i])) buf.push(inline(lines[i++]));
      out += "<p>" + buf.join("<br>") + "</p>";
    }
    return out;
  };

  const TABLE_ROW = /^\s*\|.*\|\s*$/;
  const TABLE_SEP = /^\s*\|?\s*:?-{2,}/;

  function splitRow(r) {
    const t = r.trim().replace(/^\|/, "").replace(/(^|[^\\])\|$/, "$1");
    const out = [];
    let cur = "";
    for (let k = 0; k < t.length; k++) {
      if (t[k] === "\\" && t[k + 1] === "|") { cur += "|"; k++; }
      else if (t[k] === "|") { out.push(cur.trim()); cur = ""; }
      else cur += t[k];
    }
    out.push(cur.trim());
    return out;
  }

  function blocks(src) {
    const lines = String(src ?? "").replace(/[\r\u0000]/g, "").split("\n");
    const out = [];
    let i = 0;
    while (i < lines.length) {
      const l = lines[i];
      const fence = l.match(/^```(\w*)/);
      if (fence) {
        const buf = [];
        i++;
        while (i < lines.length && !/^```/.test(lines[i])) buf.push(lines[i++]);
        i++;
        out.push({ type: "code", lang: fence[1], lines: buf });
        continue;
      }
      if (TABLE_ROW.test(l) && i + 1 < lines.length && TABLE_SEP.test(lines[i + 1])) {
        const buf = [];
        while (i < lines.length && TABLE_ROW.test(lines[i])) buf.push(lines[i++]);
        out.push({ type: "table", rows: [splitRow(buf[0])].concat(buf.slice(2).map(splitRow)) });
        continue;
      }
      if (/^>\s?/.test(l)) {
        const buf = [];
        while (i < lines.length && /^>\s?/.test(lines[i])) buf.push(lines[i++].replace(/^>\s?/, ""));
        out.push({ type: "quote", lines: buf });
        continue;
      }
      out.push({ type: "line", text: l });
      i++;
    }
    return out;
  }

  function plain(s) {
    return String(s)
      .replace(/<br\s*\/?>/gi, " ")
      .replace(/`([^`]+)`/g, "$1")
      .replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, (_, t, u) => t === u ? u : t + " (" + u + ")")
      .replace(/\*\*([^*]+)\*\*/g, "$1")
      .replace(/(^|[^*])\*([^*\s][^*]*)\*/g, "$1$2")
      .replace(/~~([^~]+)~~/g, "$1")
      .replace(/\s+/g, " ")
      .trim();
  }

  function tsvCell(s) {
    const t = plain(s);
    return /"/.test(t) ? '"' + t.replace(/"/g, '""') + '"' : t;
  }

  window.mdTables = function (src) {
    return blocks(src).filter(b => b.type === "table").map(b => b.rows);
  };

  window.mdToTSV = function (src) {
    return window.mdTables(src).map(rows => rows.map(r => r.map(tsvCell).join("\t")).join("\n")).join("\n\n");
  };

  function jiraInline(s, inTable) {
    const keep = [];
    const hold = h => { keep.push(h); return "\u0000" + (keep.length - 1) + "\u0000"; };
    s = String(s).replace(/\u0000/g, "");
    s = s.replace(/`([^`]+)`/g, (_, c) => hold("{{" + c.replace(/[{}|]/g, m => "\\" + m) + "}}"));
    s = s.replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g, (_, t, u) => hold("[" + t + "|" + u + "]"));
    s = s.replace(/[{}[\]]/g, m => "\\" + m);
    if (inTable) s = s.replace(/\|/g, "\\|");
    s = s.replace(/\*\*([^*]+)\*\*/g, (_, t) => hold("*" + t + "*"));
    s = s.replace(/(^|[^*])\*([^*\s][^*]*)\*/g, "$1_$2_");
    s = s.replace(/~~([^~]+)~~/g, "-$1-");
    for (let n = 0; n < 3 && /\u0000\d+\u0000/.test(s); n++) s = s.replace(/\u0000(\d+)\u0000/g, (_, i) => keep[+i] ?? "");
    return s;
  }

  function jiraTable(rows) {
    const cell = c => jiraInline(c, true).replace(/&lt;br\s*\/?&gt;|<br\s*\/?>/gi, "\\\\").trim() || " ";
    return rows.map((r, n) => n === 0 ? "||" + r.map(cell).join("||") + "||" : "|" + r.map(cell).join("|") + "|").join("\n");
  }

  window.mdToJira = function (src) {
    const out = [];
    let stack = [];
    for (const b of blocks(src)) {
      if (b.type === "code") { stack = []; out.push(b.lang ? "{code:" + b.lang + "}" : "{code}", ...b.lines, "{code}"); continue; }
      if (b.type === "table") { stack = []; out.push(jiraTable(b.rows)); continue; }
      if (b.type === "quote") { stack = []; out.push("{quote}", window.mdToJira(b.lines.join("\n")), "{quote}"); continue; }
      const l = b.text;
      const li = l.match(/^(\s*)([-*+]|\d+[.)])\s+(.*)/);
      if (li) {
        const indent = li[1].length;
        const ch = /\d/.test(li[2]) ? "#" : "*";
        while (stack.length && stack[stack.length - 1].indent > indent) stack.pop();
        if (stack.length && stack[stack.length - 1].indent === indent) stack[stack.length - 1].ch = ch;
        else stack.push({ indent, ch });
        let t = li[3];
        const cb = t.match(/^\[([ xX])\]\s+(.*)/);
        if (cb) t = (cb[1] === " " ? "☐ " : "☑ ") + cb[2];
        out.push(stack.map(x => x.ch).join("") + " " + jiraInline(t));
        continue;
      }
      stack = [];
      const h = l.match(/^(#{1,6})\s+(.*)/);
      if (h) { out.push("h" + h[1].length + ". " + jiraInline(h[2])); continue; }
      if (/^\s*([-*_])\s*\1\s*\1\s*$/.test(l)) { out.push("----"); continue; }
      out.push(jiraInline(l));
    }
    return out.join("\n").replace(/\n{3,}/g, "\n\n").trim();
  };
})();
