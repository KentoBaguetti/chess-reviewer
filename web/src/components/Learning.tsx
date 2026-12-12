import { useEffect, useState } from "react";
import { Link } from "../navigation";
import { Openings } from "./Openings";
import { Practice } from "./Practice";

export function Learning({ openingsQuery }: { openingsQuery?: string }) {
  const studyingOpenings = openingsQuery !== undefined;
  const [lastLesson, setLastLesson] = useState(openingsQuery);
  useEffect(() => {
    if (openingsQuery !== undefined) setLastLesson(openingsQuery);
  }, [openingsQuery]);
  const lesson = openingsQuery ?? lastLesson;
  return <>
    <nav className="learning-nav" aria-label="Learning">
      <Link href="/learning" aria-current={studyingOpenings ? undefined : "page"}>Practice</Link>
      <Link href={lesson ? `/learning/openings?${lesson}` : "/learning/openings"} aria-current={studyingOpenings ? "page" : undefined}>Openings</Link>
    </nav>
    <div hidden={studyingOpenings}><Practice /></div>
    <div hidden={!studyingOpenings}>{lesson !== undefined && <Openings search={new URLSearchParams(lesson)} />}</div>
  </>;
}
