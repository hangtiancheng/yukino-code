import type { Message } from "../../../packages/yukino/src/conversation/index.ts";

export const openaiInputs: Message[][] = [
  [
    {
      role: "assistant",
      content: "",
      toolUses: [
        {
          toolUseId: "call-1",
          toolName: "ComputerUse",
          providerItemId: "cu_1",
          arguments: {
            actions: [
              { type: "click", x: 10, y: 20 },
              { type: "double_click", x: 1, y: 2 },
              {
                type: "drag",
                path: [
                  { x: 1, y: 2 },
                  { x: 2, y: 3 },
                ],
                keys: ["CTRL"],
              },
              { type: "keypress", keys: ["ENTER"] },
              { type: "move", x: 1, y: 2 },
              { type: "scroll", x: 0, y: 0, scrollX: 100, scrollY: -200 },
              { type: "screenshot" },
              { type: "type", text: "中文" },
              { type: "wait" },
              { type: "unknown" },
              { type: "click", x: 0 },
            ],
            pendingSafetyChecks: [
              { id: "safety-1", code: "", message: "check" },
            ],
            status: "in_progress",
          },
        },
      ],
    },
    {
      role: "user",
      content: "",
      toolResults: [
        {
          toolUseId: "call-1",
          content: "screenshot",
          contentBlocks: [
            {
              type: "image",
              source: {
                type: "base64",
                media_type: "image/png",
                data: "aGVsbG8=",
              },
            },
          ],
          isError: false,
        },
      ],
    },
  ],
  [
    {
      role: "assistant",
      content: "",
      toolUses: [
        {
          toolUseId: "call-1",
          toolName: "ComputerUse",
          arguments: { actions: [], status: "unknown" },
        },
      ],
    },
    {
      role: "user",
      content: "",
      toolResults: [{ toolUseId: "call-1", content: "failed", isError: true }],
    },
  ],
  [
    {
      role: "assistant",
      content: "calling",
      toolUses: [
        {
          toolUseId: "tool-1",
          toolName: "Fetch",
          arguments: { url: "https://example.com" },
        },
      ],
    },
    {
      role: "user",
      content: "trailing",
      toolResults: [
        {
          toolUseId: "tool-1",
          content: "output",
          contentBlocks: [
            {
              type: "image",
              source: {
                type: "base64",
                media_type: "image/png",
                data: "aGVsbG8=",
              },
            },
            {
              type: "document",
              title: "report",
              source: { type: "text", data: "文档", media_type: "text/plain" },
            },
            {
              type: "document",
              source: {
                type: "base64",
                data: "cGRm",
                media_type: "application/pdf",
              },
            },
            {
              type: "document",
              source: { type: "url", url: "https://example.com/report.pdf" },
            },
          ],
          isError: false,
        },
      ],
    },
  ],
  [
    {
      role: "user",
      content: "",
      toolResults: [
        {
          toolUseId: "orphan",
          content: "plain",
          contentBlocks: [{ type: "text", text: "ignored" }],
          isError: false,
        },
      ],
    },
  ],
  [
    {
      role: "assistant",
      content: "answer",
      thinkingBlocks: [
        { type: "thinking", thinking: "reason", signature: "rs_test" },
        { type: "thinking", thinking: "omitted", signature: "other" },
      ],
    },
  ],
];

export const computerInputs: Record<string, unknown>[] = [
  { action: "left_click", coordinate: [10, 20] },
  { action: "click", x: 0, y: 0, button: "back" },
  { action: "right_click", x: 10, y: 20, keys: ["CTRL"] },
  { action: "double_click", coordinate: [0, 1] },
  { action: "triple_click", coordinate: [10, 20] },
  { action: "mouse_move", coordinate: [5, 9] },
  { action: "key", text: "CTRL+S" },
  { action: "keypress", keys: ["ENTER"] },
  { action: "type", text: "hello 中文" },
  { action: "cursor_position" },
  { action: "left_mouse_down" },
  { action: "left_mouse_up" },
  { action: "left_click_drag", start_coordinate: [0, 1], coordinate: [4, 8] },
  {
    action: "drag",
    path: [
      { x: 1, y: 2 },
      { x: 3, y: 4 },
    ],
  },
  { action: "scroll", scroll_amount: 3, scroll_direction: "up" },
  { action: "scroll", scroll_amount: 3, scroll_direction: "down" },
  { action: "scroll", scroll_amount: 3, scroll_direction: "left" },
  { action: "scroll", scroll_amount: 3, scroll_direction: "right" },
  { action: "scroll", scroll_x: -120, scroll_y: 300, coordinate: [0, 0] },
  { action: "scroll", scroll_y: 0 },
  { action: "hold_key", keys: ["CTRL"], duration: 0 },
  { action: "wait", duration: 0 },
  { action: "left_click" },
  { action: "type" },
  { action: "key" },
  { action: "zoom", region: [0, 0, 0, 0] },
  {},
  { action: "wait", actions: [{ type: "wait" }] },
];
