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
        out += "<pre><code>" + esc(buf.join("\n")) + "</code></pre>";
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
})();
