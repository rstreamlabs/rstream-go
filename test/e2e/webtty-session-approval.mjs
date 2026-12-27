// See LICENSE file in the project root for license information.

import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const [root, dir] = process.argv.slice(2);
const sdk = await import(pathToFileURL(join(root, "packages/webtty/dist/index.mjs")));
const read = (file) => readFile(join(dir, file), "utf8");
const client = await read("classical.keys.pub");
const server = await read("server.keys.pub");
const keyset = await sdk.workspaceProtectionV2.generateSigning();
const from = Math.floor(Date.now() / 1000);
const payload = {
  client: (await sdk.parseWebTTYPublicKeyring(client)).fingerprint,
  not_after: from + 600,
  not_before: from,
  server: (await sdk.parseWebTTYPublicKeyring(server)).fingerprint,
  suite: 3,
  type: "workspace.webtty.session.approve",
  v: 1,
};
const signature = await sdk.workspaceProtectionV2.sign(
  keyset.privateKey,
  new TextEncoder().encode(JSON.stringify(payload)),
);
const session = {
  authority: sdk.encodeWebTTYE2EKeyMaterial(keyset.publicKey),
  not_before: payload.not_before,
  not_after: payload.not_after,
  signature: sdk.encodeWebTTYE2EKeyMaterial(signature),
};
await writeFile(
  join(dir, "session.json"),
  JSON.stringify([{ keyring: JSON.parse(client), session }]),
);
console.log(sdk.encodeWebTTYE2EKeyMaterial(keyset.keyId));
