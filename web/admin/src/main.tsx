/* @refresh reload */
import "@opencode/ui/styles";
import "./index.css";
import { render } from "solid-js/web";
import { MetaProvider, Title } from "@solidjs/meta";
import App from "./App";

const root = document.getElementById("root");
if (!root) throw new Error("Root element #root was not found.");

render(
  () => (
    <MetaProvider>
      <Title>owo admin</Title>
      <App />
    </MetaProvider>
  ),
  root,
);
