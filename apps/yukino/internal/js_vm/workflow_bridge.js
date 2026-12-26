/**
 * Workflow bridge — evaluated inside the Go (goja) embedded JS runtime, not
 * Node. Kept as JS because the host loads it as raw source text. Installs
 * `globalThis.__workflowCall` (JSON-encoding invoke + budget accounting),
 * runs the workflow body, then serializes its result.
 *
 * @param {(config: unknown) => (() => Promise<void>)} setup Builds the flush fn.
 * @param {string} config JSON-encoded workflow configuration.
 * @param {{ serialize: (value: unknown) => string | undefined }} controls
 * @param {() => Promise<unknown>} body The workflow body to execute.
 * @param {(name: string, raw: unknown) => Promise<unknown>} invoke Host call.
 * @param {() => number} spent Current budget spent.
 * @returns {Promise<unknown>} The parsed workflow result (or undefined).
 */
(setup, config, controls, body, invoke, spent) => {
  "use strict";
  const parse = JSON.parse.bind(JSON);
  const stringify = JSON.stringify.bind(JSON);
  globalThis.__workflowCall = async (name, raw) => {
    try {
      const data = await invoke(name, raw);
      return stringify({ data, budgetSpent: spent() });
    } catch (error) {
      error.budgetSpent = spent();
      throw error;
    }
  };
  const flush = setup(parse(config));
  return (async () => {
    const result = await body();
    await flush();
    const json = controls.serialize(result);
    return json === undefined ? undefined : parse(json);
  })();
};
