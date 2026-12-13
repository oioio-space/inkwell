// The text a document's stored chunks make, loaded by Automerge as automerge-repo 2.5.6 loads it
// (StorageSubsystem.loadDoc: snapshots first, then incrementals, concatenated, then loadIncremental).
// For WC1's native walk (block WC1f), from frontend/: `node scripts/wc1-stored-text.mjs` with
// {"snapshots": [base64…], "incrementals": [base64…]} on stdin; prints {"text": …}.
import { readFileSync } from "node:fs";
import { next as A } from "@automerge/automerge";

const { snapshots, incrementals } = JSON.parse(readFileSync(0, "utf8"));
const chunks = [...snapshots, ...incrementals].map((b64) => Buffer.from(b64, "base64"));
const doc = A.loadIncremental(A.init(), Buffer.concat(chunks));
process.stdout.write(JSON.stringify({ text: doc.text ?? null }));
