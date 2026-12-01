import type { QueryClient } from "@tanstack/react-query";
import { createRoute, lazyRouteComponent, redirect } from "@tanstack/react-router";
import { z } from "zod";
import { isProblem } from "@/api/problem";
import { setupQueries } from "@/api/setup";
import { currentUserQueries } from "@/api/users";
import { rootRoute } from "./root";

/**
 * Who is signed in, for a page behind sign-in. When signed out, it goes to
 * sign-in, which returns to href afterwards.
 */
export async function requireSignIn(queryClient: QueryClient, href: string) {
  try {
    const user = await queryClient.ensureQueryData(currentUserQueries.current());
    return { user };
  } catch (error) {
    if (isProblem(error) && error.status === 401) {
      throw redirect({ to: "/sign-in", search: { redirect: href } });
    }
    throw error;
  }
}

const SetupWizard = lazyRouteComponent(() => import("@/features/setup/SetupWizard"), "SetupWizard");

export const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/setup",
  beforeLoad: async ({ context }) => {
    // This waits, because whether setup is still needed decides whether
    // this page shows.
    const setup = await context.queryClient.ensureQueryData(setupQueries.state());
    if (!setup.required) throw redirect({ to: "/" });
  },
  component: SetupWizard,
});

const SignInScreen = lazyRouteComponent(() => import("@/features/auth/SignInScreen"), "SignInScreen");

export const signInRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/sign-in",
  // Where to return after signing in, which is the page the expired
  // session was on.
  validateSearch: z.object({ redirect: z.string().optional().catch(undefined) }),
  component: SignInScreen,
});

const InviteScreen = lazyRouteComponent(() => import("@/features/auth/InviteScreen"), "InviteScreen");

/** An invite link. It's public, so whoever it was sent to can become a user. */
export const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/invite/$token",
  component: InviteScreen,
});

const LinkScreen = lazyRouteComponent(() => import("@/features/auth/LinkScreen"), "LinkScreen");

/**
 * The /link page, Link a device, where another device's code is answered.
 * It opens from the device's QR code, with the code and its server filled
 * in, or from the account menu. It's behind sign-in but outside the app's
 * shell. A signed-out visitor signs in and comes back.
 */
export const linkRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/link",
  validateSearch: z.object({
    code: z.string().optional().catch(undefined),
    server: z.string().optional().catch(undefined),
  }),
  // This waits, because who is signed in decides whether the page or
  // sign-in shows.
  beforeLoad: ({ context, location }) => requireSignIn(context.queryClient, location.href),
  // Another code is a new page, with fresh state.
  remountDeps: ({ search }) => search.code ?? "",
  component: LinkScreen,
});
