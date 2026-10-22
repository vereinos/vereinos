import { Route, Routes } from 'react-router';
import { AppShell } from '@/components/app-shell';
import { HomePage } from '@/pages/home';
import { NotFoundPage } from '@/pages/not-found';

export function App() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<HomePage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
