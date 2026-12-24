#!/usr/bin/env node
/**
 * release-notes.mjs vX.Y.Z: fail unless package.json is at X.Y.Z, then print
 * that version's CHANGELOG section, which becomes the GitHub Release's notes.
 * `npm run check` already holds Cargo.toml to package.json.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const read = (file) => readFileSync(resolve(import.meta.dirname, "..", file), "utf8");
const fail = (message) => {
  console.error(message);
  process.exit(1);
};

const tag = process.argv[2] ?? fail("usage: release-notes.mjs vX.Y.Z");
const { version } = JSON.parse(read("package.json"));
if (tag !== `v${version}`) fail(`tag ${tag} but package.json says ${version}`);

const section = read("CHANGELOG.md")
  .split(/^## /m)
  .find((part) => part.startsWith(`[${version}]`));
const notes = section?.slice(section.indexOf("\n")).trim();
if (!notes) fail(`CHANGELOG.md has no section for ${version}`);
console.log(notes);
