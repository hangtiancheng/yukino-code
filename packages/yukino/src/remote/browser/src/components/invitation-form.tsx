import { useState } from "react";

import { Button } from "#/components/ui/button.js";
import { Input } from "#/components/ui/input.js";
import {
  ACCESS_TOKEN_KEY,
  REMOTE_AUTH_REQUIRED,
  REMOTE_INVITE_INVALID,
  REMOTE_INVITE_REJECTED,
} from "#/constants.js";
import { invitationToken } from "#/lib/invitation.js";

export function InvitationForm() {
  const [error, setError] = useState(() =>
    window.sessionStorage.getItem(ACCESS_TOKEN_KEY)
      ? REMOTE_INVITE_REJECTED
      : "",
  );

  return (
    <form
      className="m-auto w-[calc(100%-2rem)] max-w-md overflow-y-auto rounded-3xl border border-border bg-panel p-6 shadow-xl sm:p-8"
      onSubmit={(event) => {
        event.preventDefault();
        const form = event.currentTarget;
        const value = new FormData(form).get("invitation");
        const token =
          typeof value === "string" &&
          invitationToken(value, window.location.origin);
        if (!token) {
          setError(REMOTE_INVITE_INVALID);
          return;
        }
        setError("");
        form.reset();
        window.location.replace(
          `#${new URLSearchParams({ token }).toString()}`,
        );
      }}
    >
      <span className="brand-mark mb-4 block size-12" aria-hidden="true" />
      <h1 className="text-2xl font-semibold tracking-tight text-bright">
        Connect to Yukino
      </h1>
      <p className="mt-2 mb-5 leading-relaxed text-muted">
        {REMOTE_AUTH_REQUIRED}
      </p>
      {error && (
        <p role="alert" className="mb-2 text-sm text-error">
          {error}
        </p>
      )}
      <div className="flex gap-2">
        <Input
          name="invitation"
          type="password"
          autoComplete="off"
          aria-label="Invitation URL"
          placeholder="Paste invitation URL"
          required
          className="h-10"
        />
        <Button
          type="submit"
          variant="default"
          size="lg"
          className="h-10 cursor-pointer px-4"
        >
          Connect
        </Button>
      </div>
    </form>
  );
}
