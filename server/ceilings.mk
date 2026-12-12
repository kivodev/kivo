# The ceilings make ceilings holds the code-health counts to. A count may fall
# but not rise; when one falls, lower its ceiling here to match.

# Functions nothing reachable from cmd/kivo calls (deadcode).
DEADCODE_MAX     := 0
# Groups of Go clones of 50 tokens or more (dupl -t 50).
DUPL_MAX         := 21
# Count functions scoring over 20, regardless of how far above 20 they are.
# Review crossings for readability before splitting a function.
GOCOGNIT_MAX     := 43
# Count methods on *...Handlers and (*Server).serve... scoring over 15.
# Keep request parsing here and move domain decisions into services.
API_HANDLERS_MAX := 0
# Lines in clones of 50 tokens or more (jscpd): the SQL queries and the web client.
JSCPD_SQL_MAX    := 10
JSCPD_WEB_MAX    := 68
# The web client's unused files, dependencies, exports and types (knip).
KNIP_MAX         := 0
# Import cycles in the web client (madge).
MADGE_CYCLES_MAX := 0
# The apps' calls on the generated API or the HTTP client, which belong in the core.
APP_API_CALLS_MAX := 0
# The apps building what the core's session builds (its constructors).
APP_WIRING_MAX    := 0
# Server URLs the apps build themselves rather than take from the core.
APP_API_URLS_MAX  := 0
# Copies of the core's "no answer" rule (502 to 504) outside RequestProblem.
UNANSWERED_MAX    := 0
# Swift's references to Kotlin file classes (XxxKt.), which a file rename breaks.
SWIFT_KT_MAX      := 0
# Waits in the apps' video players; the core's VideoPlayer runs the timed rules.
# The Apple TV player keeps its "Ends at" line current with a 1-second tick.
APP_PLAYER_TIMERS_MAX := 4
# Numbers the apps format themselves rather than through the core's Display.
APP_FORMATS_MAX       := 0
