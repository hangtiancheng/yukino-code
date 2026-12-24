import { useEffect, useState } from "react";

interface Prompt {
  testID: string;
  title: string;
  message: string;
  action: string;
  destructive?: boolean;
  alternative?: { label: string; testID: string };
}

type Choice = "confirm" | "alternative" | "cancel";
export type Confirmation = Prompt & {
  choose: (choice: Choice) => void;
};

export function createConfirmation(show: (value?: Confirmation) => void) {
  let pending: ((choice: Choice) => void) | undefined;

  function confirm(prompt: Prompt): Promise<Choice> {
    if (pending) return Promise.resolve("cancel");
    return new Promise((resolve) => {
      pending = resolve;
      show({
        ...prompt,
        choose(choice) {
          if (pending !== resolve) return;
          pending = undefined;
          show();
          resolve(choice);
        },
      });
    });
  }

  function dispose() {
    pending?.("cancel");
    pending = undefined;
  }

  return { confirm, dispose };
}

export function useConfirmation() {
  const [confirmation, show] = useState<Confirmation>();
  const [{ confirm, dispose }] = useState(() => createConfirmation(show));
  useEffect(() => dispose, [dispose]);
  return { confirmation, confirm };
}
