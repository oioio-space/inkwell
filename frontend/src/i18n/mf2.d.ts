/** A catalog compiled at build by src/build/mf2Catalogs.ts: each message's MF2 data model, or its text. */
declare module "*.json?mf2" {
  const catalog: Record<string, string | import("messageformat").Model.Message>;
  export default catalog;
}
