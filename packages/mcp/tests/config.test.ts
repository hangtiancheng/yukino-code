import { readFileSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

import { describe, expect, it } from "vitest";

import { makeTempDir } from "./helpers.js";

import { loadConfig, loadStartupOptions } from "@/shared/config.js";

describe("MCP startup configuration", () => {
  it.each(["config.example.json", "config.http.example.json"])(
    "ships matching Go and Node templates for %s",
    (name) => {
      const cwd = path.resolve(import.meta.dirname, "..");
      const raw = readFileSync(path.join(cwd, name), "utf8");
      expect(JSON.parse(raw)).toEqual(
        JSON.parse(
          readFileSync(path.resolve(cwd, "../../apps/mcp", name), "utf8"),
        ),
      );
      const env = {};
      expect(loadStartupOptions(["--config", name], env, cwd)).toEqual({
        http: name === "config.http.example.json",
      });
      expect(loadConfig(env).index.dbPath).toBe(
        path.join(os.homedir(), ".yukino", "yukino.db"),
      );
    },
  );

  it("uses one settings file, with matching process variables taking precedence", () => {
    const cwd = makeTempDir();
    writeFileSync(
      path.join(cwd, "config.json"),
      JSON.stringify({
        transport: "http",
        host: "file",
        port: 4100,
        index: { db_path: "shared.db" },
        mysql: { url: "mysql://user:p%23ss@host/db" },
      }),
    );
    writeFileSync(
      path.join(cwd, ".env"),
      "MYSQL_URL=mysql://other/db\nPORT=4444",
    );
    const env = { HOST: "process", DOTENV_CONFIG_PATH: "config.json" };
    expect(loadStartupOptions([], env, cwd)).toEqual({ http: true });
    expect(loadConfig(env)).toMatchObject({
      host: "process",
      port: 4100,
      index: { dbPath: "shared.db" },
      mysql: { url: "mysql://user:p%23ss@host/db" },
    });
    const selected = { DOTENV_CONFIG_PATH: "absent.env" };
    loadStartupOptions(["--config", ".env"], selected, cwd);
    expect(loadConfig(selected).mysql.url).toBe("mysql://other/db");
    for (const value of [
      { port: 0 },
      { shell_path: "/bin/sh" },
      { shell_command_prefix: "set -e" },
      { sandbox: { enable_network: false } },
      { embedding: { price: { input: 1 } } },
      { mysql: { host: "db" } },
      { mysql: { url: false } },
      { transport: "sse" },
      null,
    ]) {
      writeFileSync(path.join(cwd, "config.json"), JSON.stringify(value));
      expect(() =>
        loadStartupOptions(["--config", "config.json"], {}, cwd),
      ).toThrow();
    }
  });

  it.each([
    [
      "config.json",
      '{"embedding":{"base_url":"https://project.invalid","model":"fixture"}}',
    ],
    [
      ".env",
      "EMBEDDING_BASE_URL=https://project.invalid\nEMBEDDING_MODEL=fixture",
    ],
  ])("ignores %s until explicitly selected", (file, contents) => {
    const cwd = makeTempDir();
    writeFileSync(path.join(cwd, file), contents);
    const env = { OPENAI_API_KEY: "fixture" };
    loadStartupOptions([], env, cwd);
    expect(loadConfig(env).embedding.ok).toBe(false);
    loadStartupOptions(["--config", file], env, cwd);
    expect(loadConfig(env).embedding.ok).toBe(true);
  });

  it("keeps malformed JSON values out of startup errors and stacks", () => {
    const cwd = makeTempDir();
    const file = path.join(cwd, "private.json");
    writeFileSync(file, '{"github":{"token":PRIVATE_FIXTURE}}');
    try {
      loadStartupOptions(["--config", file], {}, cwd);
    } catch (error) {
      expect(error).toBeInstanceOf(Error);
      expect((error as Error).message).toContain(file);
      expect((error as Error).stack).not.toContain("PRIVATE");
      expect((error as Error).cause).toBeUndefined();
      return;
    }
    expect.fail("Expected malformed JSON to be rejected");
  });

  it("reports numeric syntax locations without the JSON source", () => {
    const cwd = makeTempDir();
    writeFileSync(path.join(cwd, "bad.json"), '{\n"host": "value",}');
    expect(() => loadStartupOptions(["--config", "bad.json"], {}, cwd)).toThrow(
      /bad\.json at line 2, column 17/,
    );
  });

  it("handles help before reading a configuration file", () => {
    expect(
      loadStartupOptions(["--help"], { DOTENV_CONFIG_PATH: "missing.env" }),
    ).toMatchObject({ help: true });
  });
  it("accepts decimal TCP ports and rejects numeric expressions", () => {
    expect(loadConfig({ PORT: " 04200 " }).port).toBe(4200);
    for (const PORT of ["42e2", "0xff", "42.0", "0", "65536"]) {
      expect(loadConfig({ PORT }).port).toBe(3300);
    }
  });
  it("rejects missing or empty file selections", () => {
    const cwd = makeTempDir();
    expect(loadStartupOptions([], {}, cwd)).toEqual({ http: false });
    for (const args of [
      ["--config", "absent.env"],
      ["--config=.env"],
      ["--config="],
      ["--config"],
    ]) {
      expect(() => loadStartupOptions(args, {}, cwd)).toThrow();
    }
    expect(() =>
      loadStartupOptions([], { DOTENV_CONFIG_PATH: ".env" }, cwd),
    ).toThrow();
  });

  it("loads the selected backend before startup and rejects a file in the wrong format", () => {
    const cwd = makeTempDir();
    writeFileSync(
      path.join(cwd, "server.env"),
      "REDIS_URL=redis://fixture:6380",
    );
    const env = {};
    expect(
      loadStartupOptions(["--config", "server.env", "--http"], env, cwd),
    ).toEqual({ http: true });
    expect(loadConfig(env).redis.url).toBe("redis://fixture:6380");
    writeFileSync(path.join(cwd, "bad.env"), "{invalid}");
    expect(() => loadStartupOptions(["--config", "bad.env"], {}, cwd)).toThrow(
      "dotenv",
    );
  });
});

describe("loadConfig", () => {
  it("applies defaults when env is empty", () => {
    const config = loadConfig({});
    expect(config.redis).toEqual({ url: "redis://localhost:6379" });
    expect(config.index.dbPath).toBe(
      path.join(os.homedir(), ".yukino", "yukino.db"),
    );
    expect(config.docsDir).toBe(path.join(os.homedir(), ".yukino", "docs"));
    expect(config.port).toBe(3300);
    expect(config.embedding.ok).toBe(false);
  });

  it("reports every missing embedding variable", () => {
    const config = loadConfig({ EMBEDDING_MODEL: "m" });
    expect(config.embedding.ok).toBe(false);
    if (!config.embedding.ok) {
      expect(config.embedding.reason).toContain("EMBEDDING_BASE_URL");
      expect(config.embedding.reason).toContain("EMBEDDING_API_KEY");
      expect(config.embedding.reason).not.toContain("EMBEDDING_MODEL");
    }
  });

  it("builds the embedding config when fully specified", () => {
    const config = loadConfig({
      EMBEDDING_MODEL: "text-embedding-v4",
      EMBEDDING_BASE_URL: "https://example.com/v1",
      EMBEDDING_API_KEY: "sk-1",
    });
    expect(config.embedding).toEqual({
      ok: true,
      config: {
        model: "text-embedding-v4",
        baseUrl: "https://example.com/v1",
        apiKey: "sk-1",
      },
    });
  });

  it("rejects unsupported embedding protocols", () => {
    const config = loadConfig({
      EMBEDDING_PROTOCOL: "ollama",
      EMBEDDING_MODEL: "m",
      EMBEDDING_BASE_URL: "https://example.com/v1",
      EMBEDDING_API_KEY: "sk-1",
    });
    expect(config.embedding.ok).toBe(false);
    if (!config.embedding.ok) {
      expect(config.embedding.reason).toContain('"ollama"');
    }
  });

  it("accepts an explicit openai protocol", () => {
    const config = loadConfig({
      EMBEDDING_PROTOCOL: "openai",
      EMBEDDING_MODEL: "m",
      EMBEDDING_BASE_URL: "https://example.com/v1",
      EMBEDDING_API_KEY: "sk-1",
    });
    expect(config.embedding.ok).toBe(true);
  });

  it("falls back to OPENAI_API_KEY when EMBEDDING_API_KEY is unset", () => {
    const config = loadConfig({
      EMBEDDING_MODEL: "m",
      EMBEDDING_BASE_URL: "https://example.com/v1",
      OPENAI_API_KEY: "sk-openai",
    });
    expect(config.embedding).toEqual({
      ok: true,
      config: {
        model: "m",
        baseUrl: "https://example.com/v1",
        apiKey: "sk-openai",
      },
    });
  });

  it("treats empty strings as unset", () => {
    const config = loadConfig({
      EMBEDDING_MODEL: "  ",
      REDIS_URL: "",
      PORT: "",
    });
    expect(config.redis.url).toBe("redis://localhost:6379");
    expect(config.port).toBe(3300);
    expect(config.embedding.ok).toBe(false);
  });

  it("coerces PORT and honors overrides", () => {
    const config = loadConfig({
      PORT: "8080",
      YUKINO_DOCS_DIR: "/tmp/kb",
      YUKINO_INDEX_DB: "/tmp/kb/index.sqlite",
    });
    expect(config.port).toBe(8080);
    expect(config.docsDir).toBe("/tmp/kb");
    expect(config.index.dbPath).toBe("/tmp/kb/index.sqlite");
  });
});

describe("github config", () => {
  it("defaults to unconfigured when the environment is empty", () => {
    const config = loadConfig({});
    expect(config.github.token).toBe("");
    expect(config.github.hostname).toBe("");
  });

  it("prefers GITHUB_TOKEN over GH_TOKEN", () => {
    const config = loadConfig({ GITHUB_TOKEN: "a", GH_TOKEN: "b" });
    expect(config.github.token).toBe("a");
  });

  it("falls back to GH_TOKEN", () => {
    expect(loadConfig({ GH_TOKEN: "b" }).github.token).toBe("b");
  });

  it("treats a blank GITHUB_TOKEN as unset", () => {
    expect(loadConfig({ GITHUB_TOKEN: "   " }).github.token).toBe("");
  });

  it("loads the gh Enterprise host", () => {
    expect(loadConfig({ GH_HOST: "ghe.example.com" }).github.hostname).toBe(
      "ghe.example.com",
    );
  });
});

describe("database and Prometheus config", () => {
  it("uses the first etcd endpoint and preserves its scheme", () => {
    expect(
      loadConfig({ ETCD_ENDPOINTS: " https://one:2379/,http://two:2379 " }).etcd
        .url,
    ).toBe("https://one:2379");
    expect(loadConfig({ ETCD_ENDPOINTS: "one:2379,two:2379" }).etcd.url).toBe(
      "http://one:2379",
    );
  });
  it("leaves optional backends unconfigured without preventing startup", () => {
    const config = loadConfig({});
    expect(config.postgres.url).toBe("");
    expect(config.mysql.url).toBe("");
    expect(config.mongodb).toEqual({ url: "", database: "" });
    expect(config.prometheus).toEqual({
      baseUrl: "",
      token: "",
      username: "",
      password: "",
    });
  });

  it("resolves PostgreSQL URL precedence and ignores empty placeholders", () => {
    expect(
      loadConfig({
        POSTGRES_URL: "primary",
        POSTGRESQL_URL: "secondary",
        DATABASE_URL: "fallback",
      }).postgres.url,
    ).toBe("primary");
    expect(
      loadConfig({
        POSTGRES_URL: " ",
        POSTGRESQL_URL: "secondary",
        DATABASE_URL: "fallback",
      }).postgres.url,
    ).toBe("secondary");
    expect(loadConfig({ DATABASE_URL: "fallback" }).postgres.url).toBe(
      "fallback",
    );
  });

  it("loads database targets and Prometheus authentication", () => {
    const config = loadConfig({
      MYSQL_URL: "mysql://localhost/db",
      MONGODB_URL: "mongodb://localhost/db",
      MONGODB_DATABASE: "other_db",
      PROMETHEUS_BASE_URL: "https://metrics.example.com/prometheus///",
      PROMETHEUS_URL: "http://fallback:9090",
      PROMETHEUS_TOKEN: "token",
      PROMETHEUS_USERNAME: "user",
      PROMETHEUS_PASSWORD: "password",
    });
    expect(config.mysql.url).toBe("mysql://localhost/db");
    expect(config.mongodb).toEqual({
      url: "mongodb://localhost/db",
      database: "other_db",
    });
    expect(config.prometheus).toEqual({
      baseUrl: "https://metrics.example.com/prometheus",
      token: "token",
      username: "user",
      password: "password",
    });
    expect(
      loadConfig({ PROMETHEUS_URL: "http://fallback:9090/" }).prometheus
        .baseUrl,
    ).toBe("http://fallback:9090");
  });
});
