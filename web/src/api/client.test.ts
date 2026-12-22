import { expect, test } from "vitest";
import { Api, ApiError, type Fetch } from "./client";

function fake(
  status: number,
  body: unknown,
  seen: { req?: { path: string; init: RequestInit } } = {},
) {
  return (async (path: string, init: RequestInit) => {
    seen.req = { path, init };
    return new Response(status === 204 ? null : JSON.stringify(body), {
      status,
    });
  }) as unknown as typeof fetch;
}

test("login posts the credentials and returns the typed session", async () => {
  const seen: { req?: { path: string; init: RequestInit } } = {};
  const api = new Api(
    fake(
      200,
      { token: "t", expiresAt: "x", accountId: "a", deviceId: "d" },
      seen,
    ),
  );
  const r = await api.login({ username: "Jules", password: "pw" });
  expect(r.token).toBe("t");
  expect(seen.req?.path).toBe("/v1/session");
  expect(seen.req?.init.method).toBe("POST");
  expect(JSON.parse(seen.req?.init.body as string)).toEqual({
    username: "Jules",
    password: "pw",
  });
});

test("the bearer token is sent when there is one", async () => {
  const seen: { req?: { path: string; init: RequestInit } } = {};
  const api = new Api(
    fake(200, { accountId: "a", username: "u", deviceId: "d", serverAdmin: false }, seen),
    () => "fls_tok",
  );
  await api.me();
  expect((seen.req?.init.headers as Record<string, string>).Authorization).toBe(
    "Bearer fls_tok",
  );
});

test("an error carries the server message and status", async () => {
  const api = new Api(
    fake(401, { error: "that username or password is not right" }),
  );
  await expect(
    api.login({ username: "a", password: "b" }),
  ).rejects.toMatchObject({
    message: "that username or password is not right",
    status: 401,
  });
});

test("an unreachable server gives a plain message", async () => {
  const api = new Api((async () => {
    throw new TypeError("network");
  }) as unknown as typeof fetch);
  const err = await api.setupStatus().catch((e) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect(err.status).toBe(0);
});

test("no content is fine", async () => {
  const api = new Api(fake(204, null));
  await expect(api.logout()).resolves.toBeUndefined();
});

test("recovery kit calls send the passphrase and file to the kit routes with the session", async () => {
  const seen: { url: string; body: unknown; auth: string | null }[] = [];
  const f: Fetch = async (url, init) => {
    seen.push({
      url: String(url),
      body: JSON.parse(String(init?.body ?? "null")),
      auth: new Headers(init?.headers).get("Authorization"),
    });
    return new Response(JSON.stringify({ file: "kit", saved: true }), {
      status: 200,
    });
  };
  const api = new Api(f, () => "tok");
  await api.exportRecoveryKit("a long kit passphrase");
  await api.confirmRecoveryKit("kit", "a long kit passphrase");
  expect(seen.map((s) => s.url)).toEqual([
    "/v1/recovery-kit",
    "/v1/recovery-kit/confirm",
  ]);
  expect(seen[1].body).toEqual({
    file: "kit",
    passphrase: "a long kit passphrase",
  });
  expect(seen.every((s) => s.auth === "Bearer tok")).toBe(true);
});
