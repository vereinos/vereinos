import { PEOPLE_SECTIONS } from './destinations';
import { SectionTabs } from './structure-tabs';

/** The pages of the destination "People": the list of people and other access. */
export function PeopleTabs() {
  return <SectionTabs sections={PEOPLE_SECTIONS} label="nav.peopleTabs" marker="data-people-tabs" />;
}
