declare const __YUKINO_VERSION__: string;

declare module "virtual:yukino-reference" {
  interface Topic {
    id: string;
    title: string;
  }

  const chapters: (Topic & { topics: Topic[]; html: string })[];
  export default chapters;
}
