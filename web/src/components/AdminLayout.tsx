import { NavLink, Outlet } from "react-router-dom";
import { cn } from "@/lib/utils";

const tabs = [
  { to: "/admin/users", label: "Users" },
  { to: "/admin/audit", label: "Audit log" },
];

export function AdminLayout() {
  return (
    <div className="mx-auto max-w-6xl space-y-4">
      <nav
        aria-label="Admin sections"
        className="flex w-fit gap-1 rounded-lg border border-border bg-card p-1 text-sm"
      >
        {tabs.map(({ to, label }) => (
          <NavLink
            key={to}
            to={to}
            className={({ isActive }) =>
              cn(
                "rounded-md px-3 py-1.5 font-medium transition-colors",
                isActive
                  ? "bg-secondary text-secondary-foreground"
                  : "text-muted-foreground hover:bg-muted hover:text-foreground",
              )
            }
          >
            {label}
          </NavLink>
        ))}
      </nav>
      <Outlet />
    </div>
  );
}
