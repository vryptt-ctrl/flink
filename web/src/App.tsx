import { lazy, Suspense, useEffect } from "react";
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { setUnauthorizedHandler } from "@/lib/api";
import { useMe } from "@/lib/useMe";
import { AppShell } from "@/components/AppShell";
import { AdminLayout } from "@/components/AdminLayout";
import Login from "@/pages/Login";
import Setup from "@/pages/Setup";
import Files from "@/pages/Files";
import NotFound from "@/pages/NotFound";
import { PreviewDialog, PreviewPage } from "@/components/PreviewDialog";

const Shares = lazy(() => import("@/pages/Shares"));
const Trash = lazy(() => import("@/pages/Trash"));
const AdminUsers = lazy(() => import("@/pages/AdminUsers"));
const AdminAudit = lazy(() => import("@/pages/AdminAudit"));

function FullPageLoader() {
  return (
    <div className="grid min-h-screen place-items-center text-sm text-muted-foreground">
      Loading…
    </div>
  );
}

function RequireAuth() {
  const me = useMe();
  if (me.isLoading) return <FullPageLoader />;
  if (me.data?.setupRequired) return <Navigate to="/setup" replace />;
  if (!me.data?.user) return <Navigate to="/login" replace />;
  return <Outlet />;
}

function RequireAdmin() {
  const me = useMe();
  if (me.data?.user?.isAdmin !== true) return <Navigate to="/files" replace />;
  return <Outlet />;
}

function AuthEvents() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  useEffect(() => {
    setUnauthorizedHandler(() => {
      queryClient.setQueryData(["me"], { user: null, csrfToken: "", setupRequired: false });
      navigate("/login");
    });
    return () => setUnauthorizedHandler(null);
  }, [navigate, queryClient]);

  return null;
}

function AppRoutes() {
  const location = useLocation();
  const background = (location.state as { backgroundLocation?: typeof location } | null)
    ?.backgroundLocation;

  return (
    <>
      <Suspense fallback={<div className="p-8 text-sm text-muted-foreground">Loading…</div>}>
        <Routes location={background ?? location}>
        <Route path="/login" element={<Login />} />
        <Route path="/setup" element={<Setup />} />

        <Route element={<RequireAuth />}>
          <Route element={<AppShell />}>
            <Route index element={<Navigate to="/files" replace />} />
            <Route path="files/*" element={<Files />} />
            <Route path="files/preview" element={<PreviewPage />} />
            <Route path="shares" element={<Shares />} />
            <Route path="trash" element={<Trash />} />

            <Route element={<RequireAdmin />}>
              <Route element={<AdminLayout />}>
                <Route path="admin/users" element={<AdminUsers />} />
                <Route path="admin/audit" element={<AdminAudit />} />
              </Route>
            </Route>

            <Route path="*" element={<NotFound />} />
          </Route>
        </Route>
      </Routes>
      </Suspense>

      {background && (
        <Routes>
          <Route path="files/preview" element={<PreviewDialog />} />
        </Routes>
      )}
    </>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthEvents />
      <AppRoutes />
    </BrowserRouter>
  );
}
