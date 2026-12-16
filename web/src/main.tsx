import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "@fontsource-variable/stix-two-text/wght.css";
import "@fontsource-variable/libre-franklin/wght.css";
import "@fontsource-variable/source-code-pro/wght.css";
import "./theme.css";

createRoot(document.getElementById("root")!).render(<StrictMode><App /></StrictMode>);
