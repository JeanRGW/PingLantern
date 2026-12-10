import { useEffect, useState } from 'react';
import { AdminDashboard } from './components/AdminDashboard';
import { StatusPage } from './components/StatusPage';

export function App() {
  const [route, setRoute] = useState<'public' | 'admin'>(() =>
    window.location.pathname.startsWith('/admin') ? 'admin' : 'public',
  );

  useEffect(() => {
    const onPop = () => {
      setRoute(window.location.pathname.startsWith('/admin') ? 'admin' : 'public');
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const navigate = (target: 'public' | 'admin') => {
    const path = target === 'admin' ? '/admin' : '/';
    if (window.location.pathname !== path) {
      window.history.pushState({}, '', path);
    }
    setRoute(target);
  };

  return route === 'admin' ? (
    <AdminDashboard onBackPublic={() => navigate('public')} />
  ) : (
    <StatusPage onOpenAdmin={() => navigate('admin')} />
  );
}
