import { Link } from "../navigation";
import { Openings } from "./Openings";
import { Practice } from "./Practice";

export function Learning({ openingsQuery }: { openingsQuery?: string }) {
  const studyingOpenings = openingsQuery !== undefined;
  return <>
    <nav className="learning-nav" aria-label="Learning">
      <Link href="/learning" aria-current={studyingOpenings ? undefined : "page"}>Practice</Link>
      <Link href="/learning/openings" aria-current={studyingOpenings ? "page" : undefined}>Openings</Link>
    </nav>
    <div hidden={studyingOpenings}><Practice /></div>
    {studyingOpenings && <Openings search={new URLSearchParams(openingsQuery)} />}
  </>;
}
