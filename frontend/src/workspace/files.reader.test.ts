import { afterEach, expect, it } from "vitest";
import { type Device, project, publish, quiet, shutdownLive, type, until } from "./ed1kit";

afterEach(shutdownLive);

it("ED1-T16 ED-17 a reader's outside edit is kept, never shared; restoring the shared version converges", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "data.csv", "1\n");
  await until(net, all, () => b.disk.files.get("data.csv"), "!1\n");
  b.locked = true;
  b.disk.edit("data.csv", "!1\nreader\n");
  b.docs.notify("data.csv");
  type(a, "data.csv", "2");
  await quiet(net, all);
  expect(b.docs.banners).toContainEqual({
    kind: "diverged",
    path: "data.csv",
    kept: false,
    canShare: false,
  });
  expect(b.disk.files.get("data.csv")).toBe("!1\nreader\n");
  expect(a.docs.handleAt("data.csv")?.doc()?.text).toBe("2!1\n");
  expect(b.docs.handleAt("data.csv")?.doc()?.text).toBe("2!1\n");
  await b.docs.restore("data.csv");
  await until(net, all, () => b.disk.files.get("data.csv"), "2!1\n");
  expect(b.docs.banners).toEqual([]);
});

it("ED1-T17 ED-17 a file kept unshared stays unshared when its reader is promoted; only « Partager ma version » shares it", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "data.csv", "1\n");
  await until(net, all, () => b.disk.files.get("data.csv"), "!1\n");
  b.locked = true;
  b.disk.edit("data.csv", "!1\nreader\n");
  b.docs.notify("data.csv");
  b.docs.keep("data.csv");
  b.locked = false;
  b.docs.rightsChanged();
  type(a, "data.csv", "2");
  await quiet(net, all);
  expect(b.docs.banners).toContainEqual({
    kind: "diverged",
    path: "data.csv",
    kept: true,
    canShare: true,
  });
  expect(a.docs.handleAt("data.csv")?.doc()?.text).toBe("2!1\n");
  expect(b.disk.files.get("data.csv")).toBe("!1\nreader\n");
  await b.docs.share("data.csv");
  await until(net, all, () => a.docs.handleAt("data.csv")?.doc()?.text, "2!1\nreader\n");
});
