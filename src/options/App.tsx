import React from "react";
import { HashRouter, Route, Routes } from "react-router-dom";
import { Portfolio } from "./components/Portfolio";

const App: React.FC = () => (
  <HashRouter>
    <a
      className="skip-link"
      href="#main-content"
      onClick={(event) => {
        event.preventDefault();
        const main = document.getElementById("main-content");
        main?.focus();
        main?.scrollIntoView();
      }}
    >
      跳到主要内容
    </a>
    <Routes>
      <Route path="*" element={<Portfolio />} />
    </Routes>
  </HashRouter>
);

export default App;
