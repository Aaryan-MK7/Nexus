import { StrictMode, useCallback, useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { fetchStatus, type ServiceStatus } from './status.mjs';
import './style.css';

function App() {
  const [status, setStatus] = useState<ServiceStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  const pending = useRef<AbortController | null>(null);
  const refresh = useCallback(async () => {
    pending.current?.abort();
    const controller = new AbortController();
    pending.current = controller;
    setStatus(null);
    setError(false);
    setLoading(true);
    try {
      const result = await fetchStatus('nexus-controller', { signal: controller.signal });
      if (!controller.signal.aborted) setStatus(result);
    } catch {
      if (!controller.signal.aborted) setError(true);
    } finally {
      if (!controller.signal.aborted) setLoading(false);
    }
  }, []);
  useEffect(() => { void refresh(); return () => pending.current?.abort(); }, [refresh]);
  return (
    <main>
      <header><a className="wordmark" href="https://github.com/Aaryan-MK7/Nexus">nexus<span>.</span></a><span className="eyebrow">Local development · v0.2</span></header>
      <section className="intro"><p className="eyebrow">Your machines. One cluster.</p><h1>Nexus development</h1><p className="description">The foundation for trusted-machine task coordination. Inspect the real local controller—not a simulated cluster.</p></section>
      <section className="status-panel" aria-labelledby="status-title">
        <div className="section-heading"><h2 id="status-title">Controller status</h2><button disabled={loading} onClick={() => void refresh()} aria-label="Refresh status">{loading ? 'Checking…' : 'Refresh status'}</button></div>
        <div className="status-grid" aria-live="polite" aria-busy={loading}>
          <div><p className="eyebrow">Development controller</p><strong data-testid="service-connection">{loading ? 'Checking' : status?.live ? 'Live' : 'Unavailable'}</strong></div>
          <div><p className="eyebrow">Execution readiness</p><strong data-testid="product-readiness">Not ready</strong><p className="small">Task dispatch is intentionally disabled.</p></div>
          <div><p className="eyebrow">Backend version</p><strong className="version">{status?.version ?? 'Not connected'}</strong></div>
        </div>
        {error && <p role="alert" className="error">Service unavailable. Start the local development backend and refresh. Invalid responses are rejected.</p>}
        <p className="small">Liveness is not execution readiness. No jobs, workers, or artifacts can be submitted through this scaffold.</p>
      </section>
      <div className="details-grid">
        <section aria-labelledby="implemented"><p className="eyebrow">Implemented foundation</p><h2 id="implemented">Explicit state. Bounded scope.</h2><ul><li>Loopback-only controller and read-only status CLI</li><li>Task validation, state transitions, and lease value types</li><li>Overflow-safe resource fitting and pure worker selection</li><li>Worker configuration checks that never start execution</li></ul></section>
        <section aria-labelledby="deferred"><p className="eyebrow">Not implemented</p><h2 id="deferred">The next layers.</h2><ul><li>Durable SQLite job authority and dispatch</li><li>Enrollment, mTLS, and a running worker protocol</li><li>Bounded process execution and verified artifact storage</li><li>Live cluster metrics, retries, and recovery orchestration</li></ul></section>
      </div>
      <footer><span>Development scaffold · no benchmark claims</span><a href="https://github.com/Aaryan-MK7/Nexus#readme">Architecture and milestones ↗</a></footer>
    </main>
  );
}

createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>);
