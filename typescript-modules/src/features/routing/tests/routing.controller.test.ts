import assert from "node:assert/strict";
import test from "node:test";
import { RoutingController } from "../controller/routing.controller";
import { RoutingState } from "../state/routing.state";

test("reset clears the state flags", () => {
  const state = new RoutingState();
  state.hasError = true;
  new RoutingController(state).reset();
  assert.equal(state.hasError, false);
});
