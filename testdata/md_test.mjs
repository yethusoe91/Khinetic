import { readFileSync } from "node:fs";
import { createContext, runInContext } from "node:vm";

const src = readFileSync(new URL("../web/md.js", import.meta.url), "utf8");
const ctx = { window: {} };
createContext(ctx);
runInContext(src, ctx);
const md = ctx.window.md;

const attacks = [
  "<script>alert(1)</script>",
  "hello <script src=//evil.test/x.js></script>",
  "<img src=x onerror=alert(1)>",
  "<svg onload=alert(1)>",
  '<a href="javascript:alert(1)">x</a>',
  "[click](javascript:alert(1))",
  "[click](JaVaScRiPt:alert(1))",
  "[click](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)",
  "[click](vbscript:msgbox(1))",
  "[x](http://ok.test\" onmouseover=\"alert(1))",
  '[x](http://ok.test/"onmouseover="alert(1)")',
  "http://ok.test/\"><script>alert(1)</script>",
  "`<img src=x onerror=alert(1)>`",
  "```html\n<script>alert(1)</script>\n```",
  "| a | b |\n|---|---|\n| <img src=x onerror=alert(1)> | <br><script>x</script> |",
  "# <iframe src=javascript:alert(1)>",
  "> <body onload=alert(1)>",
  "- [x] <img src=x onerror=alert(1)>",
  "**<b onclick=alert(1)>bold</b>**",
  "*[a](http://x.test/*y*\" onclick=\"alert(1))*",
  "\u00000\u0000 and `code`",
  "data:text/html,<script>alert(1)</script>",
  "![img](data:image/svg+xml,<svg onload=alert(1)>)",
];

const failures = [];
for (const input of attacks) {
  let out;
  try {
    out = md(input);
  } catch (err) {
    failures.push(`${JSON.stringify(input)} threw ${err}`);
    continue;
  }
  const tags = [...out.matchAll(/<\/?([a-zA-Z0-9]+)([^>]*)>/g)];
  for (const [whole, name, attrs] of tags) {
    if (!/^(p|br|strong|em|del|code|pre|a|h[1-6]|hr|blockquote|ul|ol|li|input|div|table|thead|tbody|tr|th|td)$/.test(name)) {
      failures.push(`${JSON.stringify(input)} produced tag <${name}>: ${out}`);
    }
    if (/\son[a-z]+\s*=/i.test(attrs)) failures.push(`${JSON.stringify(input)} produced event handler: ${whole}`);
    for (const m of attrs.matchAll(/(href|src)\s*=\s*"([^"]*)"/gi)) {
      if (!/^https?:\/\//.test(m[2])) failures.push(`${JSON.stringify(input)} produced ${m[1]}=${m[2]}`);
    }
    const leftover = attrs.replace(/\s(href|target|rel|class|type|disabled|checked)(="[^"]*")?/g, "").trim();
    if (leftover && leftover !== "/") failures.push(`${JSON.stringify(input)} produced unexpected attributes ${JSON.stringify(leftover)} in ${whole}`);
  }
}

const linked = [
  ["see https://a.test/*x* now", '<p>see <a href="https://a.test/*x*" target="_blank" rel="noopener">https://a.test/*x*</a> now</p>'],
  ["[docs at https://a.test](https://b.test)", '<p><a href="https://b.test" target="_blank" rel="noopener">docs at https://a.test</a></p>'],
];
for (const [input, want] of linked) {
  const got = md(input);
  if (got !== want) failures.push(`md(${JSON.stringify(input)}) = ${got}, want ${want}`);
}

const ok = [
  ["**bold** and *em*", "<p><strong>bold</strong> and <em>em</em></p>"],
  ["[site](https://example.com)", '<p><a href="https://example.com" target="_blank" rel="noopener">site</a></p>'],
  ["`a<b`", "<p><code>a&lt;b</code></p>"],
];
for (const [input, want] of ok) {
  const got = md(input);
  if (got !== want) failures.push(`md(${JSON.stringify(input)}) = ${got}, want ${want}`);
}

if (failures.length) {
  console.error(failures.join("\n"));
  process.exit(1);
}
console.log(`ok ${attacks.length} attacks, ${ok.length} renders`);
