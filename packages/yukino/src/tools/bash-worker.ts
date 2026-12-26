import { join, posix, sep } from "node:path";

import { Bash, ReadWriteFs, type IFileSystem } from "just-bash";
import { z } from "zod";

const root = process.cwd();
const cwd = posix.resolve("/", root.split(sep).join("/"));
const disk = new ReadWriteFs({ root, allowSymlinks: false });
const response = z.object({ id: z.number().int(), allowed: z.boolean() });
const pending = new Map<number, (allowed: boolean) => void>();
let nextId = 0;
process.on("message", (message: unknown) => {
  const { id, allowed } = response.parse(message);
  pending.get(id)?.(allowed);
  pending.delete(id);
});
process.once("disconnect", () => {
  for (const resolve of pending.values()) {
    resolve(false);
  }
  pending.clear();
});

async function access(path: string, write = false): Promise<string> {
  const relative = posix.relative(cwd, posix.resolve(cwd, path));
  if (
    relative === ".." ||
    relative.startsWith("../") ||
    (write && !relative) ||
    (sep === "\\" && /[:\\]/u.test(relative)) ||
    !process.connected ||
    !process.send
  ) {
    throw new Error(`EACCES: permission denied, '${path}'`);
  }
  const id = nextId++;
  const allowed = await new Promise<boolean>((resolve) => {
    pending.set(id, resolve);
    process.send?.(
      { id, path: join(root, relative), write },
      (error: Error | null) => {
        if (error) {
          pending.delete(id);
          resolve(false);
        }
      },
    );
  });
  if (!allowed) {
    throw new Error(`EACCES: permission denied, '${path}'`);
  }
  return `/${relative}`;
}

async function write(path: string): Promise<string> {
  const file = await access(path, true);
  // ReadWriteFs may also create missing parents for redirects, copies and moves.
  for (
    let parent = posix.dirname(file);
    parent !== "/";
    parent = posix.dirname(parent)
  ) {
    if (await disk.exists(parent)) {
      break;
    }
    await access(posix.join(cwd, parent), true);
  }
  return file;
}

// Recursive disk operations run inside ReadWriteFs, so check descendants first.
async function checkTree(
  path: string,
  remove: boolean,
  dest?: string,
): Promise<string> {
  const file = await access(path);
  if (remove) {
    await write(path);
  }
  if (dest) {
    await write(dest);
  }
  if ((await disk.lstat(file)).isDirectory) {
    for (const name of await disk.readdir(file)) {
      await checkTree(
        posix.join(path, name),
        remove,
        dest && posix.join(dest, name),
      );
    }
  }
  return file;
}

const fs: IFileSystem = {
  resolvePath: (base, path) => posix.resolve(base, path),
  getAllPaths: () => [],
  realpath: async (path) =>
    posix.join(cwd, await disk.realpath(await access(path))),
  readFile: async (path, options) => disk.readFile(await access(path), options),
  readFileBytes: async (path) => disk.readFileBytes(await access(path)),
  readFileBuffer: async (path) => disk.readFileBuffer(await access(path)),
  writeFile: async (path, content, options) =>
    disk.writeFile(await write(path), content, options),
  appendFile: async (path, content, options) =>
    disk.appendFile(await write(path), content, options),
  exists: (path) =>
    access(path).then(
      (file) => disk.exists(file),
      () => false,
    ),
  stat: async (path) =>
    cwd.startsWith(path + "/") ? disk.stat("/") : disk.stat(await access(path)),
  // cd resolves each path component. Ancestors are virtual directories.
  lstat: async (path) =>
    cwd.startsWith(path + "/")
      ? disk.stat("/")
      : disk.lstat(await access(path)),
  mkdir: async (path, options) => disk.mkdir(await write(path), options),
  createExclusive: async (path, options) =>
    disk.createExclusive(await write(path), options),
  readdir: async (path) => disk.readdir(await access(path)),
  readdirWithFileTypes: async (path) =>
    disk.readdirWithFileTypes(await access(path)),
  rm: async (path, options) => {
    const target = await write(path);
    if (options?.recursive && (await disk.exists(target))) {
      await checkTree(path, true);
    }
    await disk.rm(target, options);
  },
  cp: async (src, dest, options) =>
    disk.cp(await checkTree(src, false, dest), await write(dest), options),
  mv: async (src, dest) =>
    disk.mv(await checkTree(src, true, dest), await write(dest)),
  chmod: async (path, mode) => disk.chmod(await write(path), mode),
  symlink: async (target, path) =>
    disk.symlink(await access(target), await write(path)),
  link: async (target, path) => {
    await access(target);
    await disk.link(await write(target), await write(path));
  },
  readlink: async (path) => disk.readlink(await access(path)),
  utimes: async (path, atime, mtime) =>
    disk.utimes(await write(path), atime, mtime),
};

try {
  process.stderr.write(
    "[just-bash: workspace files and built-in commands only]\n",
  );
  const shell = new Bash({ fs, cwd, env: { HOME: cwd } });
  const result = await shell.exec(process.argv[2]);
  process.stdout.write(result.stdout);
  process.stderr.write(result.stderr);
  process.exitCode = result.exitCode;
} catch (error) {
  process.stderr.write(
    `just-bash: ${error instanceof Error ? error.message : String(error)}\n`,
  );
  process.exitCode = 1;
} finally {
  if (process.connected) {
    process.disconnect();
  }
}
