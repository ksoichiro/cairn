import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { InstancesPage } from "./features/instances/InstancesPage.tsx";
import "./styles/global.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("missing #root element");
}

const queryClient = new QueryClient();

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <InstancesPage />
    </QueryClientProvider>
  </StrictMode>,
);
