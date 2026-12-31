import {
  ClientMessageSchema,
  type ClientMessage,
} from "../../../packages/yukino/src/remote/protocol.ts";

type Inputs = {
  [K in ClientMessage["type"]]: Extract<ClientMessage, { type: K }>["data"][];
};
const workspace = { requestId: "id", path: "a" };
const app = { requestId: "id", appId: "app" };
const inputs: Inputs = {
  user_message: [{ content: "hello" }],
  permission_response: [{ id: "id", response: "allowAlways" }],
  ask_user_response: [{ id: "id", answers: { q: "yes" } }],
  plan_approval_response: [{ id: "id", choice: "feedback", feedback: "ok" }],
  set_permission_mode: [{ mode: "default" }],
  model_select: [{ model: "test" }],
  provider_select: [{ index: 0 }],
  provider_save: [
    {
      name: "local",
      protocol: "anthropic",
      model: "m",
      base_url: "https://example.org",
      api_key: "test",
      thinking: "off",
    },
  ],
  rewind_action: [{ snapshotId: "id", action: "code_only" }],
  workspace_request: [
    { ...workspace, op: "list" },
    { ...workspace, op: "read" },
    { ...workspace, op: "save", version: "v", content: "雪" },
  ],
  file_complete_request: [{ requestId: "id", query: "q" }],
  image_upload: [{ clientId: "id", name: "f", dataBase64: "YQ==" }],
  mcp_app_request: [
    { ...app, method: "read_resource", params: { uri: "ui://example" } },
    { ...app, method: "call_tool", params: { name: "tool", arguments: {} } },
  ],
  model_list_request: [{}],
  provider_list_request: [{}],
  rewind_list_request: [{}],
  background_shells: [{}],
  ping: [{}],
  cancel: [null],
};

const cases: { input: unknown; valid: boolean }[] = [];
function check(input: unknown) {
  cases.push({ input, valid: ClientMessageSchema.safeParse(input).success });
}
const values = [
  undefined,
  null,
  {},
  [],
  false,
  0,
  -1,
  1.5,
  Number.MAX_SAFE_INTEGER,
  2 ** 53,
  "",
  " ",
  "\ufeff",
  "test",
  "allow",
  "deny",
  "yolo",
  "defer",
  "manual",
  "acceptEdits",
  "plan",
  "bypassPermissions",
  "conversation_only",
  "code_and_conversation",
  "openai",
  "openai-compat",
  "low",
  "minimal",
  "medium",
  "high",
  "xhigh",
  "max",
  "list",
  "read",
  "save",
  { q: 1 },
];
for (const [type, examples] of Object.entries(inputs)) {
  for (const data of examples) {
    ClientMessageSchema.parse({ type, data });
    check({ type, data });
    check({ type, data, unexpected: true });
    check({ type });
    for (const value of [null, {}, [], false, 0, ""]) {
      check({ type, data: value });
    }
    if (data === null) {
      continue;
    }
    check({ type, data: { ...data, unexpected: true } });
    for (const key of Object.keys(data)) {
      for (const value of values) {
        check({ type, data: { ...data, [key]: value } });
      }
    }
  }
}
check({ type: "unknown", data: {} });
process.stdout.write(JSON.stringify({ types: Object.keys(inputs), cases }));
