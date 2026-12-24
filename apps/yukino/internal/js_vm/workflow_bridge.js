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
