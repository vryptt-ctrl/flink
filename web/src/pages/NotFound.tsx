import { Link } from "react-router-dom";

export default function NotFound() {
  return (
    <div className="mx-auto grid max-w-md place-items-center gap-3 py-24 text-center">
      <p className="text-5xl font-bold text-primary">404</p>
      <h1 className="text-xl font-semibold">Page not found</h1>
      <p className="text-sm text-muted-foreground">
        The page you are looking for does not exist or has moved.
      </p>
      <Link to="/files" className="text-sm font-medium text-primary hover:underline">
        Back to files
      </Link>
    </div>
  );
}
