import { useState } from "react";

import { Button } from "#/components/ui/button.js";
import { Input } from "#/components/ui/input.js";
import {
  ACCESS_TOKEN_KEY,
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
      className="mx-auto w-full max-w-5xl px-3 py-2 sm:px-8"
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
