import { discoverProject } from "../../../packages/yukino/src/project/discovery.ts";

const fingerprints = await Promise.all(
  process.argv
    .slice(2)
    .map(async (cwd) => (await discoverProject(cwd)).fingerprint),
);
process.stdout.write(JSON.stringify(fingerprints));
