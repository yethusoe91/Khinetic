import { readFileSync } from "node:fs";
import { createContext, runInContext } from "node:vm";

const src = readFileSync(new URL("../web/md.js", import.meta.url), "utf8");
const ctx = { window: {} };
createContext(ctx);
runInContext(src, ctx);
const { mdTables, mdToTSV, mdToJira } = ctx.window;

const tsv = [
  ["plain table", "| Case | Result |\n|---|---|\n| TC-01 | pass |\n| TC-02 | fail |", "Case\tResult\nTC-01\tpass\nTC-02\tfail"],
  ["alignment row", "| a | b |\n|:---:|---:|\n| 1 | 2 |", "a\tb\n1\t2"],
  ["escaped pipe in cell", "| a | b |\n|---|---|\n| x \\| y | z |", "a\tb\nx | y\tz"],
  ["br in cell", "| a | b |\n|---|---|\n| one<br>two | z |", "a\tb\none two\tz"],
  ["inline markdown stripped", "| a | b |\n|---|---|\n| **bold** `code` | [t](http://x.test/a) |", "a\tb\nbold code\tt (http://x.test/a)"],
  ["quotes are quoted", "| a |\n|---|\n| say \"hi\" |", "a\n\"say \"\"hi\"\"\""],
  ["two tables", "| a |\n|---|\n| 1 |\n\ntext\n\n| b |\n|---|\n| 2 |", "a\n1\n\nb\n2"],
  ["table inside code fence ignored", "```\n| a | b |\n|---|---|\n| 1 | 2 |\n```", ""],
  ["no table", "just text", ""],
  ["empty cell", "| a | b |\n|---|---|\n|  | 2 |", "a\tb\n\t2"],
];

const jira = [
  ["table", "| Case | Result |\n|---|---|\n| TC-01 | pass |", "||Case||Result||\n|TC-01|pass|"],
  ["empty cell", "| a | b |\n|---|---|\n|  | 2 |", "||a||b||\n| |2|"],
  ["pipe in cell", "| a |\n|---|\n| x \\| y |", "||a||\n|x \\| y|"],
  ["br in cell", "| a |\n|---|\n| one<br>two |", "||a||\n|one\\\\two|"],
  ["headings", "# Title\n## Sub\n#### Deep", "h1. Title\nh2. Sub\nh4. Deep"],
  ["bold italic strike", "**b** and *i* and ~~s~~", "*b* and _i_ and -s-"],
  ["inline code", "use `npm test` now", "use {{npm test}} now"],
  ["link", "see [docs](https://x.test/a)", "see [docs|https://x.test/a]"],
  ["link in table cell keeps its pipe", "| a |\n|---|\n| [d](https://x.test) |", "||a||\n|[d|https://x.test]|"],
  ["literal braces escaped", "id is {id} and [TC-1]", "id is \\{id\\} and \\[TC-1\\]"],
  ["bullets", "- one\n- two", "* one\n* two"],
  ["numbered", "1. one\n2. two", "# one\n# two"],
  ["nested", "- a\n  - b\n- c", "* a\n** b\n* c"],
  ["numbered inside bullet", "- a\n  1. b", "* a\n*# b"],
  ["fence with lang", "```js\nlet a = 1;\n```", "{code:js}\nlet a = 1;\n{code}"],
  ["fence keeps markup", "```\n**x** | y\n```", "{code}\n**x** | y\n{code}"],
  ["rule", "---", "----"],
  ["quote", "> note\n> more", "{quote}\nnote\nmore\n{quote}"],
  ["checkbox", "- [x] done\n- [ ] todo", "* ☑ done\n* ☐ todo"],
  ["bug report", "## Bug: login fails\n\n**Steps**\n1. Open `/login`\n2. Enter a wrong password\n\n**Expected**\nAn error message.\n\n| Env | Value |\n|---|---|\n| Browser | Chrome |",
    "h2. Bug: login fails\n\n*Steps*\n# Open {{/login}}\n# Enter a wrong password\n\n*Expected*\nAn error message.\n\n||Env||Value||\n|Browser|Chrome|"],
];

const failures = [];
const eq = (kind, name, got, want) => { if (got !== want) failures.push(`${kind} ${name}\n  want ${JSON.stringify(want)}\n  got  ${JSON.stringify(got)}`); };

for (const [name, input, want] of tsv) eq("tsv", name, mdToTSV(input), want);
for (const [name, input, want] of jira) eq("jira", name, mdToJira(input), want);
eq("tables", "count", mdTables("| a |\n|---|\n| 1 |\n\n| b |\n|---|\n| 2 |").length, 2);
eq("tables", "none", mdTables("hello").length, 0);
eq("tables", "fenced", mdTables("```\n| a |\n|---|\n| 1 |\n```").length, 0);

if (failures.length) {
  console.error(failures.join("\n"));
  process.exit(1);
}
console.log(`ok: ${tsv.length} tsv, ${jira.length} jira cases`);
