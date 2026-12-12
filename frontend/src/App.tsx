import { Route, Routes } from "react-router";
import Layout from "./components/Layout";
import JobsPage from "./routes/JobsPage";
import LibraryPage from "./routes/LibraryPage";
import NotFoundPage from "./routes/NotFoundPage";
import NovelPage from "./routes/NovelPage";
import ReaderPage from "./routes/ReaderPage";
import SourcesPage from "./routes/SourcesPage";

export default function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<LibraryPage />} />
        <Route path="novels/:novelId" element={<NovelPage />} />
        <Route path="jobs" element={<JobsPage />} />
        <Route path="sources" element={<SourcesPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      {/* The reader is full-screen, outside the main layout */}
      <Route path="novels/:novelId/chapters/:index" element={<ReaderPage />} />
    </Routes>
  );
}
