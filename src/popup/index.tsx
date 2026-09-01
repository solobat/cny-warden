import React from "react";
import ReactDOM from "react-dom/client";
import { App } from "./App";
import "../options/index.css";
import { installDevChromeMock } from "../devChrome";

installDevChromeMock();

// Keep the extension popup isolated from the responsive options-page layout.
// The classes are also present in popup.html, but applying them here keeps the
// entry point safe when it is mounted from an alternate development template.
document.documentElement.classList.add("popup-document");
document.body.classList.add("popup-body");

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
