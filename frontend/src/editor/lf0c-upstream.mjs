// Block LF0c (gates/LF0c.toml, criterion "patch-applied"): whether a build of @lezer/markdown parses the
// minimal blank-first list item case the same fresh and incrementally. Usage: node lf0c-upstream.mjs
// /abs/path/to/dist/index.js; prints "differs" (the defect is there) or "equal".
// The build is usually an unpacked package outside the project, without node_modules: its bare imports
// (@lezer/common, @lezer/highlight) resolve from here, so the tree and its fragments share one @lezer/common.
import { registerHooks } from "node:module";
import { pathToFileURL } from "node:url";
import { TreeFragment } from "@lezer/common";

const dist = process.argv[2];
if (!dist) {
  console.error("usage: node lf0c-upstream.mjs /abs/path/to/dist/index.js");
  process.exit(2);
}
registerHooks({
  resolve: (specifier, context, nextResolve) =>
    specifier.startsWith("@lezer/")
      ? nextResolve(specifier, { ...context, parentURL: import.meta.url })
      : nextResolve(specifier, context),
});
const { parser } = await import(pathToFileURL(dist).href);

// The case of lf0c.test.ts (LF0c-1): "1. " inserted at the start of the blank line after "6. e".
const text = "```\n```\n```\n```\n```\n```\n1.\n6. e\n\n   |\n\n   e\n8.";
const at = 32;
const after = `${text.slice(0, at)}1. ${text.slice(at)}`;
const fragments = TreeFragment.applyChanges(TreeFragment.addTree(parser.parse(text)), [
  { fromA: at, toA: at, fromB: at, toB: at + 3 },
]);
const shape = (tree) => {
  const out = [];
  tree.iterate({ enter: (n) => void out.push(`${n.name}@${n.from}-${n.to}`) });
  return out.join(" ");
};
console.log(
  shape(parser.parse(after)) === shape(parser.parse(after, fragments)) ? "equal" : "differs",
);
