//! What Prism gives for one play. The host makes a new instance for every call, so nothing here is reused.
use std::ptr::null;

#[no_mangle]
pub extern "C" fn alloc(len: usize) -> *mut u8 {
    Box::leak(vec![0u8; len].into_boxed_slice()).as_mut_ptr()
}

/// Overall, Jumpstream, Handstream, Chordjack, Technical, Speed and LN (0 if this is not an LN chart); null if Prism
/// does not rate the chart. The same steps as computePlaySsrValues in Mania Tracker: the presses use the chart's own OD.
#[no_mangle]
pub unsafe extern "C" fn rate(text: *const u8, len: usize, rate: f64, od: f64, goal: f64) -> *const f64 {
    let map = chart_parser::parse_mania_beatmap(&String::from_utf8_lossy(std::slice::from_raw_parts(text, len)));
    let notes = prism::chart_notes(&map);
    let options = prism::PrismOptions { rate: Some(rate), goal: Some(goal), ..Default::default() };
    if notes.is_empty() {
        return null();
    }
    let Some(rated) = prism::analyze_prism(&notes, map.key_count, map.od, &options) else { return null() };
    let mut values: Vec<(String, f64)> = rated.values.into_iter().map(|(k, v)| (k.to_owned(), v)).collect();
    let ln_map = ln_skill::LnMap { notes: &notes, key_count: map.key_count, od: map.od };
    let ln_options = ln_skill::LnSkillOptions { rate: Some(rate), od: Some(od), score_goal: Some(goal), ..Default::default() };
    let mut ln = 0.0;
    if let Some(skill) = ln_skill::prism_play_ln_skill(&ln_map, &ln_options) {
        ln = ln_skill::published_ln_rating(&skill, Some(rated_overall(&values)));
        prism::prism_ln_lead_values(map.key_count, &mut values, ln, skill.hold_ratio);
    }
    let value = |name: &str| values.iter().find(|(k, _)| k == name).map_or(0.0, |(_, v)| *v);
    let out = ["Overall", "Jumpstream", "Handstream", "Chordjack", "Technical", "Speed"].map(value);
    let mut out = out.to_vec();
    out.push(ln);
    Box::leak(out.into_boxed_slice()).as_ptr()
}

fn rated_overall(values: &[(String, f64)]) -> f64 {
    values[0].1
}
