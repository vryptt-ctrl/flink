import { useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { FolderOpen, Link2, LogOut, Menu, Moon, ScrollText, Sun, Trash2, Users } from "lucide-react";
import { toast } from "sonner";
import { logout, type User } from "@/lib/api";
import { useMe } from "@/lib/useMe";
import { cn } from "@/lib/utils";
import { currentTheme, setTheme, type Theme } from "@/lib/theme";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";

const navItems = [
  { to: "/files", label: "Files", icon: FolderOpen },
  { to: "/shares", label: "Shares", icon: Link2 },
  { to: "/trash", label: "Trash", icon: Trash2 },
];

const adminItems = [
  { to: "/admin/users", label: "Users", icon: Users },
  { to: "/admin/audit", label: "Audit", icon: ScrollText },
];

function navClass({ isActive }: { isActive: boolean }) {
  return cn(
    "flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
    isActive
      ? "bg-secondary text-secondary-foreground"
      : "text-muted-foreground hover:bg-muted hover:text-foreground",
  );
}

function prefetchPage(to: string) {
  switch (to) {
    case "/shares":
      void import("@/pages/Shares");
      break;
    case "/trash":
      void import("@/pages/Trash");
      break;
    case "/admin/users":
      void import("@/pages/AdminUsers");
      break;
    case "/admin/audit":
      void import("@/pages/AdminAudit");
      break;
  }
}

function Sidebar({
  user,
  onSignOut,
  onNavigate,
}: {
  user?: User | null;
  onSignOut: () => void;
  onNavigate?: () => void;
}) {
  const [theme, setThemeState] = useState<Theme>(() => currentTheme());

  const toggleTheme = () => {
    const next: Theme = theme === "dark" ? "light" : "dark";
    setThemeState(next);
    setTheme(next);
  };

  return (
    <div className="flex h-full flex-col p-4">
      <div className="mb-6 flex items-center px-1">
        <img src="/brand/flink-logo-horizontal.svg" alt="FLink" className="h-8 w-auto dark:hidden" />
        <img
          src="/brand/flink-logo-horizontal-dark.svg"
          alt="FLink"
          className="hidden h-8 w-auto dark:block"
        />
      </div>

      <nav className="flex flex-col gap-1">
        {navItems.map(({ to, label, icon: Icon }) => (
          <NavLink
            key={to}
            to={to}
            className={navClass}
            onClick={onNavigate}
            onMouseEnter={() => prefetchPage(to)}
          >
            <Icon className="size-4" />
            {label}
          </NavLink>
        ))}
      </nav>

      {user?.isAdmin && (
        <>
          <p className="mb-1 mt-6 px-3 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
            Admin
          </p>
          <nav className="flex flex-col gap-1">
            {adminItems.map(({ to, label, icon: Icon }) => (
              <NavLink
                key={to}
                to={to}
                className={navClass}
                onClick={onNavigate}
                onMouseEnter={() => prefetchPage(to)}
              >
                <Icon className="size-4" />
                {label}
              </NavLink>
            ))}
          </nav>
        </>
      )}

      <div className="mt-auto flex items-center gap-2 border-t border-border pt-4">
        <span className="grid size-8 shrink-0 place-items-center rounded-full bg-secondary text-xs font-semibold text-secondary-foreground">
          {user?.username.slice(0, 2).toUpperCase()}
        </span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium">{user?.username}</p>
          <p className="text-xs text-muted-foreground">{user?.isAdmin ? "Admin" : "User"}</p>
        </div>
        <Button
          variant="ghost"
          size="icon"
          onClick={toggleTheme}
          aria-label={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
        >
          {theme === "dark" ? <Sun /> : <Moon />}
        </Button>
        <Button variant="ghost" size="icon" onClick={onSignOut} aria-label="Sign out">
          <LogOut />
        </Button>
      </div>
    </div>
  );
}

export function AppShell() {
  const me = useMe();
  const user = me.data?.user;
  const [mobileOpen, setMobileOpen] = useState(false);
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const signOut = async () => {
    try {
      await logout();
      queryClient.clear();
      navigate("/login");
    } catch {
      toast.error("Sign out failed.");
    }
  };

  return (
    <div className="min-h-screen md:grid md:grid-cols-[16rem_1fr]">
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded-md focus:bg-card focus:px-3 focus:py-2 focus:text-sm focus:shadow-lg"
      >
        Skip to content
      </a>

      <aside className="hidden border-r border-border bg-card md:sticky md:top-0 md:flex md:h-screen md:flex-col">
        <Sidebar user={user} onSignOut={signOut} />
      </aside>

      <div className="flex min-h-screen flex-col">
        <header className="flex items-center gap-3 border-b border-border bg-card px-4 py-3 md:hidden">
          <Button variant="ghost" size="icon" onClick={() => setMobileOpen(true)} aria-label="Open menu">
            <Menu />
          </Button>
          <span className="font-bold">FLink</span>
        </header>
        <main id="main-content" className="flex-1 p-4 md:p-8">
          <Outlet />
        </main>
      </div>

      <Dialog open={mobileOpen} onOpenChange={setMobileOpen}>
        <DialogContent className="left-0 top-0 h-full w-72 max-w-[85vw] translate-x-0 translate-y-0 overflow-auto rounded-none rounded-r-xl border-y-0 border-l-0 p-0">
          <DialogTitle className="sr-only">Menu</DialogTitle>
          <Sidebar user={user} onSignOut={signOut} onNavigate={() => setMobileOpen(false)} />
        </DialogContent>
      </Dialog>
    </div>
  );
}
