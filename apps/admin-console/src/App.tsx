export default function App() {
  return (
    <main className="page-shell">
      <section className="welcome-panel" aria-labelledby="page-title">
        <p className="eyebrow">AUTHCORE · ADMINISTRATION</p>
        <h1 id="page-title">Admin Console workspace</h1>
        <p className="intro">
          The React and TypeScript workspace is ready. Identity administration
          features will be added after the core domain and tenant boundaries are
          implemented.
        </p>
        <p className="status-line">
          <span className="status-dot" aria-hidden="true" />
          Frontend toolchain initialized
        </p>
      </section>
    </main>
  );
}
