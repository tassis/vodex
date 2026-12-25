import { mount } from "svelte";
import "./style.css";

const target = document.getElementById("app")!;
if (location.pathname === "/setup" || location.pathname === "/login") {
  import("./Access.svelte").then(({ default: Access }) =>
    mount(Access, { target }),
  );
} else {
  import("./App.svelte").then(({ default: App }) => mount(App, { target }));
}
