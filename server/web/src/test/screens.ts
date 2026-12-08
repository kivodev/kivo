// The screens that the routes load lazily. They are loaded along with any
// test file that renders the app, so a test's time is never spent
// compiling a screen while other workers compile theirs. Only lazy entry
// points are globbed directly so leaf components mocked by tests aren't
// raced against their vi.mock factories. knip leaves this file out.
await Promise.all(
  Object.values(
    import.meta.glob([
      "/src/features/**/*Screen.tsx",
      "/src/features/admin/{AdminLayout,ItemAdminMenu}.tsx",
      "/src/features/setup/SetupWizard.tsx",
      "/src/features/player/{SubtitleSearch,book/MiniPlayer,cast/CastRemote}.tsx",
    ]),
  ).map((load) => load()),
);
