import { Markdown } from "#/components/markdown.js";

export function UserMessage({ content }: { content: string }) {
  return (
    <div className="user-message my-4 ml-auto w-fit max-w-[92%] rounded-[1.25rem] rounded-br-md bg-user-bg px-4 py-2.5 text-user-text sm:max-w-[85%] sm:px-5 sm:py-3">
      <Markdown text={content} user />
    </div>
  );
}
